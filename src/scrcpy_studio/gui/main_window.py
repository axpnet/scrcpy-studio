from __future__ import annotations

import sys
from pathlib import Path

from PySide6.QtCore import QProcess, QTimer, Qt
from PySide6.QtGui import QKeySequence
from PySide6.QtWidgets import (
    QApplication,
    QCheckBox,
    QComboBox,
    QFileDialog,
    QFormLayout,
    QGroupBox,
    QHBoxLayout,
    QLabel,
    QLineEdit,
    QMainWindow,
    QMessageBox,
    QPlainTextEdit,
    QPushButton,
    QSpinBox,
    QTabWidget,
    QVBoxLayout,
    QWidget,
)

from ..core import cameras, commands, config, process


class MainWindow(QMainWindow):
    def __init__(self) -> None:
        super().__init__()
        self.setWindowTitle("scrcpy-studio")
        self.resize(980, 720)
        self.cfg = config.load_config()
        self.scrcpy_path: str | None = None
        self.adb_path: str | None = None
        self.proc: QProcess | None = None
        self.cameras: list[cameras.Camera] = []
        self.sizes: dict[int, cameras.CameraSizes] = {}
        self.current_sizes: list[cameras.CameraSize] = []
        self._build_ui()
        self._setup_shortcuts()
        self.refresh_tools()
        QTimer.singleShot(0, self.detect_cameras)

    def _build_ui(self) -> None:
        central = QWidget()
        self.setCentralWidget(central)
        layout = QVBoxLayout(central)

        top = QHBoxLayout()
        self.lbl_scrcpy = QLabel("scrcpy: -")
        self.lbl_adb = QLabel("adb: -")
        self.lbl_status = QLabel("")
        btn_refresh = QPushButton("Aggiorna")
        btn_refresh.clicked.connect(self.refresh_tools)
        top.addWidget(self.lbl_scrcpy)
        top.addWidget(self.lbl_adb)
        top.addStretch(1)
        top.addWidget(self.lbl_status)
        top.addWidget(btn_refresh)
        layout.addLayout(top)

        self.tabs = QTabWidget()
        layout.addWidget(self.tabs, 1)
        self.tabs.addTab(self._display_tab(), "Schermo")
        self.tabs.addTab(self._camera_tab(), "Fotocamera")

        self.log = QPlainTextEdit()
        self.log.setReadOnly(True)
        self.log.setMaximumHeight(160)
        layout.addWidget(self.log)

    def _display_tab(self) -> QWidget:
        tab = QWidget()
        form = QFormLayout(tab)
        self.dis_fullscreen = QCheckBox("Fullscreen")
        self.dis_turn_off = QCheckBox("Spegni schermo telefono")
        self.dis_awake = QCheckBox("Mantieni sveglio")
        self.dis_no_control = QCheckBox("Sola visione")
        self.dis_bitrate = QLineEdit("8M")
        self.dis_max_fps = QSpinBox()
        self.dis_max_fps.setRange(0, 240)
        self.dis_max_fps.setSpecialValueText("Auto")
        self.dis_max_size = QLineEdit("1080")
        self.dis_record = QLineEdit()
        self.dis_record.setPlaceholderText("/percorso/video.mp4")
        row = QHBoxLayout()
        btn_browse = QPushButton("Sfoglia")
        btn_browse.clicked.connect(lambda: self._browse_record(self.dis_record))
        row.addWidget(self.dis_record, 1)
        row.addWidget(btn_browse)
        record_widget = QWidget()
        record_widget.setLayout(row)
        for w in (self.dis_fullscreen, self.dis_turn_off, self.dis_awake, self.dis_no_control):
            form.addRow(w)
        form.addRow("Bitrate", self.dis_bitrate)
        form.addRow("Max FPS", self.dis_max_fps)
        form.addRow("Max size", self.dis_max_size)
        form.addRow("Registra", record_widget)
        btns = QHBoxLayout()
        self.btn_launch_display = QPushButton("Avvia")
        self.btn_stop_display = QPushButton("Ferma")
        self.btn_stop_display.setEnabled(False)
        self.btn_launch_display.clicked.connect(self.launch_display)
        self.btn_stop_display.clicked.connect(self.stop_process)
        btns.addWidget(self.btn_launch_display)
        btns.addWidget(self.btn_stop_display)
        btns.addStretch(1)
        form.addRow(btns)
        return tab

    def _camera_tab(self) -> QWidget:
        tab = QWidget()
        form = QFormLayout(tab)
        self.cam_combo = QComboBox()
        self.size_combo = QComboBox()
        self.fps_combo = QComboBox()
        self.cam_high_speed = QCheckBox("High speed")
        self.cam_torch = QCheckBox("Torcia")
        self.cam_bitrate = QLineEdit("8M")
        self.cam_record = QLineEdit()
        self.cam_record.setPlaceholderText("/percorso/fotocamera.mp4")
        row = QHBoxLayout()
        btn_browse = QPushButton("Sfoglia")
        btn_browse.clicked.connect(lambda: self._browse_record(self.cam_record))
        row.addWidget(self.cam_record, 1)
        row.addWidget(btn_browse)
        record_widget = QWidget()
        record_widget.setLayout(row)
        self.btn_detect_cameras = QPushButton("Rileva fotocamere")
        self.btn_detect_cameras.clicked.connect(self.detect_cameras)
        self.cam_combo.currentIndexChanged.connect(self.on_camera_changed)
        self.size_combo.currentIndexChanged.connect(self.on_size_changed)
        self.cam_high_speed.toggled.connect(self.on_high_speed_changed)
        form.addRow("Fotocamera", self.cam_combo)
        form.addRow("Rilevamento", self.btn_detect_cameras)
        form.addRow("Risoluzione", self.size_combo)
        form.addRow("FPS", self.fps_combo)
        form.addRow("Opzioni", self.cam_high_speed)
        form.addRow("", self.cam_torch)
        form.addRow("Bitrate", self.cam_bitrate)
        form.addRow("Registra", record_widget)
        btns = QHBoxLayout()
        self.btn_launch_camera = QPushButton("Avvia")
        self.btn_stop_camera = QPushButton("Ferma")
        self.btn_stop_camera.setEnabled(False)
        self.btn_launch_camera.clicked.connect(self.launch_camera)
        self.btn_stop_camera.clicked.connect(self.stop_process)
        btns.addWidget(self.btn_launch_camera)
        btns.addWidget(self.btn_stop_camera)
        btns.addStretch(1)
        form.addRow(btns)
        return tab

    def _setup_shortcuts(self) -> None:
        self.btn_detect_cameras.setShortcut(QKeySequence("Ctrl+R"))
        self.btn_launch_display.setShortcut(QKeySequence("Ctrl+D"))
        self.btn_launch_camera.setShortcut(QKeySequence("Ctrl+F"))
        self.log.setAccessibleName("Log scrcpy-studio")
        self.cam_combo.setAccessibleName("Fotocamera")
        self.size_combo.setAccessibleName("Risoluzione fotocamera")
        self.fps_combo.setAccessibleName("FPS fotocamera")

    def refresh_tools(self) -> None:
        self.scrcpy_path = self.cfg.get("scrcpy_path") or process.find_executable("scrcpy")
        self.adb_path = self.cfg.get("adb_path") or process.find_executable("adb")
        self.lbl_scrcpy.setText(f"scrcpy: {self.scrcpy_path or '-'}")
        self.lbl_adb.setText(f"adb: {self.adb_path or '-'}")
        self.cfg["scrcpy_path"] = self.scrcpy_path
        self.cfg["adb_path"] = self.adb_path
        config.save_config(self.cfg)

    def detect_cameras(self) -> None:
        if not self.scrcpy_path:
            self.lbl_status.setText("scrcpy non trovato")
            return
        self.lbl_status.setText("Rilevo fotocamere...")
        QApplication.setOverrideCursor(Qt.WaitCursor)
        try:
            found = cameras.list_cameras(self.scrcpy_path)
            self.sizes = cameras.list_camera_sizes(self.scrcpy_path) if found else {}
        except Exception as exc:  # noqa: BLE001
            self.lbl_status.setText("Rilevamento fotocamere fallito")
            self.append_log(f"camera detect failed: {exc}")
            QApplication.restoreOverrideCursor()
            return
        QApplication.restoreOverrideCursor()
        self.cameras = found
        self.cam_combo.blockSignals(True)
        self.cam_combo.clear()
        for cam in found:
            self.cam_combo.addItem(f"id={cam.id} {cam.facing} {cam.width}x{cam.height}", cam.id)
        self.cam_combo.blockSignals(False)
        self.lbl_status.setText(f"Fotocamere: {len(found)}")
        self.append_log(f"cameras: {[(c.id, c.facing, c.width, c.height) for c in found]}")
        if found:
            self.on_camera_changed(self.cam_combo.currentIndex())

    def selected_camera(self) -> cameras.Camera | None:
        cam_id = self.cam_combo.currentData()
        if cam_id is None:
            return None
        return next((c for c in self.cameras if c.id == int(cam_id)), None)

    def on_camera_changed(self, _index: int) -> None:
        cam = self.selected_camera()
        if cam is None:
            self.current_sizes = []
            self.size_combo.clear()
            self.fps_combo.clear()
            return
        cs = self.sizes.get(cam.id, cameras.CameraSizes())
        sizes = cs.high_speed if self.cam_high_speed.isChecked() else cs.normal
        self.current_sizes = list(sizes)
        self.size_combo.blockSignals(True)
        self.size_combo.clear()
        for size in self.current_sizes:
            suffix = " (high speed)" if size.high_speed else ""
            self.size_combo.addItem(size.label + suffix)
        self.size_combo.blockSignals(False)
        self.on_size_changed(self.size_combo.currentIndex())

    def on_size_changed(self, index: int) -> None:
        self.fps_combo.clear()
        cam = self.selected_camera()
        if not (0 <= index < len(self.current_sizes)):
            return
        size = self.current_sizes[index]
        fps_values = list(size.fps) or list(cam.fps if cam else ()) or [30, 60, 24, 25, 15, 10]
        for fps in fps_values:
            self.fps_combo.addItem(str(fps), fps)
        if self.fps_combo.count():
            self.fps_combo.setCurrentIndex(0)

    def on_high_speed_changed(self, _checked: bool) -> None:
        self.on_camera_changed(self.cam_combo.currentIndex())

    def _browse_record(self, edit: QLineEdit) -> None:
        path, _ = QFileDialog.getSaveFileName(self, "File registrazione", edit.text() or "video.mp4")
        if path:
            edit.setText(path)

    @staticmethod
    def _record_args(path: str) -> tuple[str | None, str | None]:
        if not path:
            return None, None
        suffix = Path(path).suffix.lstrip(".").lower()
        return path, suffix or None

    def _start(self, args: list[str], mode: str) -> None:
        if not self.scrcpy_path:
            QMessageBox.warning(self, "scrcpy-studio", "scrcpy non trovato nel PATH")
            return
        if self.proc is not None and self.proc.state() != QProcess.ProcessState.NotRunning:
            QMessageBox.warning(self, "scrcpy-studio", "Una sessione scrcpy e' gia' attiva")
            return
        self.proc = QProcess(self)
        self.proc.readyReadStandardOutput.connect(self._on_stdout)
        self.proc.readyReadStandardError.connect(self._on_stderr)
        self.proc.finished.connect(self._on_finished)
        self.append_log(f"$ scrcpy {' '.join(args)}")
        self.proc.start(self.scrcpy_path, args)
        self.lbl_status.setText(f"Avviato: {mode}")
        if mode == "display":
            self.btn_stop_display.setEnabled(True)
        else:
            self.btn_stop_camera.setEnabled(True)

    def launch_display(self) -> None:
        record, record_format = self._record_args(self.dis_record.text().strip())
        args = commands.display_args(
            fullscreen=self.dis_fullscreen.isChecked(),
            turn_screen_off=self.dis_turn_off.isChecked(),
            stay_awake=self.dis_awake.isChecked(),
            no_control=self.dis_no_control.isChecked(),
            video_bit_rate=self.dis_bitrate.text().strip() or None,
            max_fps=self.dis_max_fps.value() or None,
            max_size=self.dis_max_size.text().strip() or None,
            record=record,
            record_format=record_format,
        )
        self._start(args, "display")

    def launch_camera(self) -> None:
        cam = self.selected_camera()
        if cam is None:
            QMessageBox.warning(self, "scrcpy-studio", "Nessuna fotocamera rilevata")
            return
        index = self.size_combo.currentIndex()
        size = self.current_sizes[index].label if 0 <= index < len(self.current_sizes) else None
        fps = self.fps_combo.currentData()
        record, record_format = self._record_args(self.cam_record.text().strip())
        try:
            args = commands.camera_args(
                camera_id=cam.id,
                size=size,
                fps=int(fps) if fps is not None else None,
                high_speed=self.cam_high_speed.isChecked(),
                torch=self.cam_torch.isChecked(),
                video_bit_rate=self.cam_bitrate.text().strip() or None,
                record=record,
                record_format=record_format,
            )
        except ValueError as exc:
            QMessageBox.warning(self, "scrcpy-studio", str(exc))
            return
        self._start(args, "camera")

    def stop_process(self) -> None:
        if self.proc is not None and self.proc.state() != QProcess.ProcessState.NotRunning:
            self.append_log("stop requested")
            self.proc.kill()

    def _on_stdout(self) -> None:
        self.append_log(bytes(self.proc.readAllStandardOutput()).decode("utf-8", "replace"))

    def _on_stderr(self) -> None:
        self.append_log(bytes(self.proc.readAllStandardError()).decode("utf-8", "replace"))

    def _on_finished(self, exit_code: int, _exit_status) -> None:
        self.append_log(f"scrcpy exited: {exit_code}")
        self.lbl_status.setText("")
        self.btn_stop_display.setEnabled(False)
        self.btn_stop_camera.setEnabled(False)

    def append_log(self, text: str) -> None:
        if text:
            self.log.appendPlainText(text.rstrip("\n"))

    def closeEvent(self, event) -> None:
        self.stop_process()
        self.cfg["scrcpy_path"] = self.scrcpy_path
        self.cfg["adb_path"] = self.adb_path
        config.save_config(self.cfg)
        super().closeEvent(event)


def run() -> None:
    app = QApplication(sys.argv)
    app.setApplicationName("scrcpy-studio")
    window = MainWindow()
    window.show()
    sys.exit(app.exec())
