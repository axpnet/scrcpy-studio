// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

// Package i18n provides multilingual string bundles for the scrcpy-studio UI.
package i18n

import (
	"fmt"
	"os"
	"strings"
)

// Lang describes a selectable UI language.
type Lang struct {
	Code string
	Name string
}

// supported lists every selectable language, including the "auto" pseudo-entry.
var supported = []Lang{
	{Code: "auto", Name: "Auto"},
	{Code: "en", Name: "English"},
	{Code: "it", Name: "Italiano"},
	{Code: "es", Name: "Español"},
	{Code: "fr", Name: "Français"},
	{Code: "de", Name: "Deutsch"},
	{Code: "pt", Name: "Português"},
	{Code: "zh", Name: "简体中文"},
}

// concreteCodes holds the real language codes, excluding the "auto" pseudo-entry.
var concreteCodes = map[string]bool{
	"en": true,
	"it": true,
	"es": true,
	"fr": true,
	"de": true,
	"pt": true,
	"zh": true,
}

// Supported returns the list of selectable languages in display order.
func Supported() []Lang {
	out := make([]Lang, len(supported))
	copy(out, supported)
	return out
}

// DetectSystemLang returns the best matching supported language code based on
// the LC_ALL, LC_MESSAGES, LANG and LANGUAGE environment variables, checked
// in that order. It returns "en" when no supported language can be determined.
func DetectSystemLang() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		// LANGUAGE may hold a colon separated priority list, e.g. "it:en".
		for _, part := range strings.Split(os.Getenv(key), ":") {
			if code := normalizeCode(part); concreteCodes[code] {
				return code
			}
		}
	}
	return "en"
}

// normalizeCode extracts the base language code from a locale string such as
// "it_IT.UTF-8" or "zh-CN" and lowercases it.
func normalizeCode(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if i := strings.IndexAny(value, "._-@"); i >= 0 {
		value = value[:i]
	}
	return value
}

// Bundle provides translated strings for a single language.
type Bundle struct {
	code string
}

// New returns a Bundle for the given language code. An empty string or
// "auto" selects the system language via DetectSystemLang. Unknown codes
// fall back to English.
func New(code string) *Bundle {
	code = normalizeCode(code)
	switch {
	case code == "" || code == "auto":
		code = DetectSystemLang()
	case !concreteCodes[code]:
		code = "en"
	}
	return &Bundle{code: code}
}

// Code returns the normalized language code of the bundle.
func (b *Bundle) Code() string {
	return b.code
}

// T returns the translation for key in the bundle language, falling back to
// English and finally to the key itself.
func (b *Bundle) T(key string) string {
	if msgs, ok := translations[b.code]; ok {
		if s, ok := msgs[key]; ok && s != "" {
			return s
		}
	}
	if s, ok := translations["en"][key]; ok && s != "" {
		return s
	}
	return key
}

// Tf formats the translation for key with the given arguments.
func (b *Bundle) Tf(key string, args ...any) string {
	return fmt.Sprintf(b.T(key), args...)
}

// translations holds every message keyed by language code and message key.
var translations = map[string]map[string]string{
	"en": {
		// Tabs
		"tab.display":  "Display",
		"tab.camera":   "Camera",
		"tab.wireless": "Wireless",
		"tab.settings": "Settings",
		"tab.about":    "About",

		// Common buttons and labels
		"btn.start":             "Start",
		"btn.stop":              "Stop",
		"btn.save":              "Save",
		"btn.clear":             "Clear",
		"btn.detect":            "Detect",
		"btn.connect":           "Connect",
		"btn.disconnect":        "Disconnect",
		"btn.switch_wifi":       "Switch to Wi-Fi",
		"btn.connected_wifi":    "Connected via Wi-Fi",
		"label.log":             "Log",
		"label.log_placeholder": "Logs will appear here",
		"label.no_device":       "No device connected",

		// Display tab
		"card.options":          "Options",
		"card.video_record":     "Video recording",
		"opt.fullscreen":        "Fullscreen",
		"opt.turn_off_screen":   "Turn off screen while mirroring",
		"opt.stay_awake":        "Stay awake",
		"opt.no_control":        "No control (view only)",
		"field.bitrate":         "Bitrate",
		"field.max_fps":         "Max FPS",
		"field.max_size":        "Max size",
		"field.record_optional": "Record (optional)",
		"ph.record_video":       "Record video to file...",

		// Camera tab
		"card.camera_source": "Camera source",
		"card.recording":     "Recording",
		"field.camera":       "Camera",
		"field.resolution":   "Resolution",
		"field.fps":          "FPS",
		"opt.high_speed":     "High speed (low latency)",
		"opt.torch":          "Torch",
		"ph.camera_detect":   "Detect cameras",
		"ph.auto":            "Auto",
		"ph.record_camera":   "Record camera to file...",

		// Wireless tab
		"card.wireless":               "Wireless (Wi-Fi ADB)",
		"field.device_addr":           "Device address (IP:port)",
		"wireless.hint":               "Connect to the device over Wi-Fi using adb pair/connect",
		"wireless.connecting":         "Connecting...",
		"wireless.enabling":           "Enabling wireless debugging...",
		"wireless.connected_usb_hint": "Connect the device via USB first to enable wireless debugging",
		"wireless.connected":          "Connected",
		"wireless.disconnected":       "Disconnected",
		"wireless.enter_addr":         "Enter the device address",
		"wireless.no_adb":             "adb not found",
		"wireless.enable_failed":      "Failed to enable wireless debugging",
		"wireless.connect_failed":     "Connection failed",
		"wireless.disconnect_failed":  "Disconnection failed",

		// Settings tab
		"card.toolchain":             "Toolchain",
		"card.appearance":            "Appearance",
		"field.scrcpy_path":          "scrcpy path",
		"field.adb_path":             "adb path",
		"field.language":             "Language",
		"field.theme":                "Theme",
		"theme.auto":                 "Auto",
		"theme.dark":                 "Dark",
		"theme.light":                "Light",
		"ph.scrcpy_path":             "Path to scrcpy binary",
		"ph.adb_path":                "Path to adb binary",
		"settings.hint":              "Paths are saved automatically when changed",
		"settings.saved":             "Settings saved",
		"settings.save_failed":       "Failed to save settings",
		"settings.restart_lang_hint": "Language changes apply after restart",

		// About tab
		"about.version":     "Version",
		"about.desc":        "A graphical interface for scrcpy, the tool to display and control Android devices on your desktop.",
		"about.developer":   "Developer",
		"about.license":     "License",
		"about.repository":  "Repository",
		"card.tech_details": "Technical details",
		"about.go_runtime":  "Go runtime",
		"about.platform":    "Platform",
		"about.ui_toolkit":  "UI toolkit",
		"about.mcp_server":  "MCP server",

		// Status
		"status.active":            "Active",
		"status.scrcpy_not_found":  "scrcpy not found",
		"status.detecting_cameras": "Detecting cameras...",
	},
	"it": {
		// Tabs
		"tab.display":  "Schermo",
		"tab.camera":   "Fotocamera",
		"tab.wireless": "Wireless",
		"tab.settings": "Impostazioni",
		"tab.about":    "Informazioni",

		// Common buttons and labels
		"btn.start":             "Avvia",
		"btn.stop":              "Ferma",
		"btn.save":              "Salva",
		"btn.clear":             "Pulisci",
		"btn.detect":            "Rileva",
		"btn.connect":           "Connetti",
		"btn.disconnect":        "Disconnetti",
		"btn.switch_wifi":       "Passa a Wi-Fi",
		"btn.connected_wifi":    "Connesso via Wi-Fi",
		"label.log":             "Log",
		"label.log_placeholder": "I log appariranno qui",
		"label.no_device":       "Nessun dispositivo connesso",

		// Display tab
		"card.options":          "Opzioni",
		"card.video_record":     "Registrazione video",
		"opt.fullscreen":        "Schermo intero",
		"opt.turn_off_screen":   "Spegni lo schermo durante il mirroring",
		"opt.stay_awake":        "Mantieni attivo",
		"opt.no_control":        "Nessun controllo (solo visualizzazione)",
		"field.bitrate":         "Bitrate",
		"field.max_fps":         "FPS max",
		"field.max_size":        "Dimensione max",
		"field.record_optional": "Registra (opzionale)",
		"ph.record_video":       "Registra video su file...",

		// Camera tab
		"card.camera_source": "Sorgente fotocamera",
		"card.recording":     "Registrazione",
		"field.camera":       "Fotocamera",
		"field.resolution":   "Risoluzione",
		"field.fps":          "FPS",
		"opt.high_speed":     "Alta velocità (bassa latenza)",
		"opt.torch":          "Torcia",
		"ph.camera_detect":   "Rileva fotocamere",
		"ph.auto":            "Auto",
		"ph.record_camera":   "Registra fotocamera su file...",

		// Wireless tab
		"card.wireless":               "Wireless (ADB Wi-Fi)",
		"field.device_addr":           "Indirizzo del dispositivo (IP:porta)",
		"wireless.hint":               "Connetti il dispositivo via Wi-Fi usando adb pair/connect",
		"wireless.connecting":         "Connessione in corso...",
		"wireless.enabling":           "Abilitazione debug wireless in corso...",
		"wireless.connected_usb_hint": "Collega prima il dispositivo via USB per abilitare il debug wireless",
		"wireless.connected":          "Connesso",
		"wireless.disconnected":       "Disconnesso",
		"wireless.enter_addr":         "Inserisci l'indirizzo del dispositivo",
		"wireless.no_adb":             "adb non trovato",
		"wireless.enable_failed":      "Impossibile abilitare il debug wireless",
		"wireless.connect_failed":     "Connessione fallita",
		"wireless.disconnect_failed":  "Disconnessione fallita",

		// Settings tab
		"card.toolchain":             "Toolchain",
		"card.appearance":            "Aspetto",
		"field.scrcpy_path":          "Percorso di scrcpy",
		"field.adb_path":             "Percorso di adb",
		"field.language":             "Lingua",
		"field.theme":                "Tema",
		"theme.auto":                 "Auto",
		"theme.dark":                 "Scuro",
		"theme.light":                "Chiaro",
		"ph.scrcpy_path":             "Percorso del binario scrcpy",
		"ph.adb_path":                "Percorso del binario adb",
		"settings.hint":              "I percorsi vengono salvati automaticamente quando modificati",
		"settings.saved":             "Impostazioni salvate",
		"settings.save_failed":       "Impossibile salvare le impostazioni",
		"settings.restart_lang_hint": "Le modifiche alla lingua richiedono il riavvio",

		// About tab
		"about.version":     "Versione",
		"about.desc":        "Un'interfaccia grafica per scrcpy, lo strumento per mostrare e controllare i dispositivi Android sul desktop.",
		"about.developer":   "Sviluppatore",
		"about.license":     "Licenza",
		"about.repository":  "Repository",
		"card.tech_details": "Dettagli tecnici",
		"about.go_runtime":  "Runtime Go",
		"about.platform":    "Piattaforma",
		"about.ui_toolkit":  "Toolkit UI",
		"about.mcp_server":  "Server MCP",

		// Status
		"status.active":            "Attivo",
		"status.scrcpy_not_found":  "scrcpy non trovato",
		"status.detecting_cameras": "Rilevamento fotocamere in corso...",
	},
	"es": {
		// Tabs
		"tab.display":  "Pantalla",
		"tab.camera":   "Cámara",
		"tab.wireless": "Inalámbrico",
		"tab.settings": "Ajustes",
		"tab.about":    "Acerca de",

		// Common buttons and labels
		"btn.start":             "Iniciar",
		"btn.stop":              "Detener",
		"btn.save":              "Guardar",
		"btn.clear":             "Limpiar",
		"btn.detect":            "Detectar",
		"btn.connect":           "Conectar",
		"btn.disconnect":        "Desconectar",
		"btn.switch_wifi":       "Cambiar a Wi-Fi",
		"btn.connected_wifi":    "Conectado por Wi-Fi",
		"label.log":             "Registro",
		"label.log_placeholder": "Los registros aparecerán aquí",
		"label.no_device":       "Ningún dispositivo conectado",

		// Display tab
		"card.options":          "Opciones",
		"card.video_record":     "Grabación de video",
		"opt.fullscreen":        "Pantalla completa",
		"opt.turn_off_screen":   "Apagar la pantalla durante la duplicación",
		"opt.stay_awake":        "Mantener activo",
		"opt.no_control":        "Sin control (solo vista)",
		"field.bitrate":         "Tasa de bits",
		"field.max_fps":         "FPS máx.",
		"field.max_size":        "Tamaño máx.",
		"field.record_optional": "Grabar (opcional)",
		"ph.record_video":       "Grabar video en archivo...",

		// Camera tab
		"card.camera_source": "Fuente de cámara",
		"card.recording":     "Grabación",
		"field.camera":       "Cámara",
		"field.resolution":   "Resolución",
		"field.fps":          "FPS",
		"opt.high_speed":     "Alta velocidad (baja latencia)",
		"opt.torch":          "Linterna",
		"ph.camera_detect":   "Detectar cámaras",
		"ph.auto":            "Auto",
		"ph.record_camera":   "Grabar cámara en archivo...",

		// Wireless tab
		"card.wireless":               "Inalámbrico (ADB Wi-Fi)",
		"field.device_addr":           "Dirección del dispositivo (IP:puerto)",
		"wireless.hint":               "Conecta el dispositivo por Wi-Fi usando adb pair/connect",
		"wireless.connecting":         "Conectando...",
		"wireless.enabling":           "Habilitando depuración inalámbrica...",
		"wireless.connected_usb_hint": "Conecta primero el dispositivo por USB para habilitar la depuración inalámbrica",
		"wireless.connected":          "Conectado",
		"wireless.disconnected":       "Desconectado",
		"wireless.enter_addr":         "Introduce la dirección del dispositivo",
		"wireless.no_adb":             "adb no encontrado",
		"wireless.enable_failed":      "Error al habilitar la depuración inalámbrica",
		"wireless.connect_failed":     "Conexión fallida",
		"wireless.disconnect_failed":  "Desconexión fallida",

		// Settings tab
		"card.toolchain":             "Herramientas",
		"card.appearance":            "Apariencia",
		"field.scrcpy_path":          "Ruta de scrcpy",
		"field.adb_path":             "Ruta de adb",
		"field.language":             "Idioma",
		"field.theme":                "Tema",
		"theme.auto":                 "Auto",
		"theme.dark":                 "Oscuro",
		"theme.light":                "Claro",
		"ph.scrcpy_path":             "Ruta del binario scrcpy",
		"ph.adb_path":                "Ruta del binario adb",
		"settings.hint":              "Las rutas se guardan automáticamente al cambiar",
		"settings.saved":             "Ajustes guardados",
		"settings.save_failed":       "Error al guardar los ajustes",
		"settings.restart_lang_hint": "Los cambios de idioma se aplican al reiniciar",

		// About tab
		"about.version":     "Versión",
		"about.desc":        "Una interfaz gráfica para scrcpy, la herramienta para mostrar y controlar dispositivos Android en tu escritorio.",
		"about.developer":   "Desarrollador",
		"about.license":     "Licencia",
		"about.repository":  "Repositorio",
		"card.tech_details": "Detalles técnicos",
		"about.go_runtime":  "Runtime de Go",
		"about.platform":    "Plataforma",
		"about.ui_toolkit":  "Toolkit de UI",
		"about.mcp_server":  "Servidor MCP",

		// Status
		"status.active":            "Activo",
		"status.scrcpy_not_found":  "scrcpy no encontrado",
		"status.detecting_cameras": "Detectando cámaras...",
	},
	"fr": {
		// Tabs
		"tab.display":  "Écran",
		"tab.camera":   "Caméra",
		"tab.wireless": "Sans fil",
		"tab.settings": "Paramètres",
		"tab.about":    "À propos",

		// Common buttons and labels
		"btn.start":             "Démarrer",
		"btn.stop":              "Arrêter",
		"btn.save":              "Enregistrer",
		"btn.clear":             "Effacer",
		"btn.detect":            "Détecter",
		"btn.connect":           "Connecter",
		"btn.disconnect":        "Déconnecter",
		"btn.switch_wifi":       "Passer en Wi-Fi",
		"btn.connected_wifi":    "Connecté en Wi-Fi",
		"label.log":             "Journal",
		"label.log_placeholder": "Les journaux apparaîtront ici",
		"label.no_device":       "Aucun appareil connecté",

		// Display tab
		"card.options":          "Options",
		"card.video_record":     "Enregistrement vidéo",
		"opt.fullscreen":        "Plein écran",
		"opt.turn_off_screen":   "Éteindre l'écran pendant la recopie",
		"opt.stay_awake":        "Maintenir actif",
		"opt.no_control":        "Aucun contrôle (affichage seul)",
		"field.bitrate":         "Débit binaire",
		"field.max_fps":         "FPS max",
		"field.max_size":        "Taille max",
		"field.record_optional": "Enregistrer (optionnel)",
		"ph.record_video":       "Enregistrer la vidéo dans un fichier...",

		// Camera tab
		"card.camera_source": "Source caméra",
		"card.recording":     "Enregistrement",
		"field.camera":       "Caméra",
		"field.resolution":   "Résolution",
		"field.fps":          "FPS",
		"opt.high_speed":     "Haute vitesse (faible latence)",
		"opt.torch":          "Lampe torche",
		"ph.camera_detect":   "Détecter les caméras",
		"ph.auto":            "Auto",
		"ph.record_camera":   "Enregistrer la caméra dans un fichier...",

		// Wireless tab
		"card.wireless":               "Sans fil (ADB Wi-Fi)",
		"field.device_addr":           "Adresse de l'appareil (IP:port)",
		"wireless.hint":               "Connectez l'appareil en Wi-Fi avec adb pair/connect",
		"wireless.connecting":         "Connexion en cours...",
		"wireless.enabling":           "Activation du débogage sans fil...",
		"wireless.connected_usb_hint": "Connectez d'abord l'appareil en USB pour activer le débogage sans fil",
		"wireless.connected":          "Connecté",
		"wireless.disconnected":       "Déconnecté",
		"wireless.enter_addr":         "Saisissez l'adresse de l'appareil",
		"wireless.no_adb":             "adb introuvable",
		"wireless.enable_failed":      "Échec de l'activation du débogage sans fil",
		"wireless.connect_failed":     "Échec de la connexion",
		"wireless.disconnect_failed":  "Échec de la déconnexion",

		// Settings tab
		"card.toolchain":             "Chaîne d'outils",
		"card.appearance":            "Apparence",
		"field.scrcpy_path":          "Chemin de scrcpy",
		"field.adb_path":             "Chemin d'adb",
		"field.language":             "Langue",
		"field.theme":                "Thème",
		"theme.auto":                 "Auto",
		"theme.dark":                 "Sombre",
		"theme.light":                "Clair",
		"ph.scrcpy_path":             "Chemin du binaire scrcpy",
		"ph.adb_path":                "Chemin du binaire adb",
		"settings.hint":              "Les chemins sont enregistrés automatiquement",
		"settings.saved":             "Paramètres enregistrés",
		"settings.save_failed":       "Échec de l'enregistrement des paramètres",
		"settings.restart_lang_hint": "Le changement de langue s'applique au redémarrage",

		// About tab
		"about.version":     "Version",
		"about.desc":        "Une interface graphique pour scrcpy, l'outil permettant d'afficher et de contrôler les appareils Android sur votre bureau.",
		"about.developer":   "Développeur",
		"about.license":     "Licence",
		"about.repository":  "Dépôt",
		"card.tech_details": "Détails techniques",
		"about.go_runtime":  "Runtime Go",
		"about.platform":    "Plateforme",
		"about.ui_toolkit":  "Toolkit UI",
		"about.mcp_server":  "Serveur MCP",

		// Status
		"status.active":            "Actif",
		"status.scrcpy_not_found":  "scrcpy introuvable",
		"status.detecting_cameras": "Détection des caméras en cours...",
	},
	"de": {
		// Tabs
		"tab.display":  "Anzeige",
		"tab.camera":   "Kamera",
		"tab.wireless": "WLAN",
		"tab.settings": "Einstellungen",
		"tab.about":    "Über",

		// Common buttons and labels
		"btn.start":             "Starten",
		"btn.stop":              "Stoppen",
		"btn.save":              "Speichern",
		"btn.clear":             "Leeren",
		"btn.detect":            "Erkennen",
		"btn.connect":           "Verbinden",
		"btn.disconnect":        "Trennen",
		"btn.switch_wifi":       "Zu WLAN wechseln",
		"btn.connected_wifi":    "Über WLAN verbunden",
		"label.log":             "Protokoll",
		"label.log_placeholder": "Protokolle erscheinen hier",
		"label.no_device":       "Kein Gerät verbunden",

		// Display tab
		"card.options":          "Optionen",
		"card.video_record":     "Videoaufnahme",
		"opt.fullscreen":        "Vollbild",
		"opt.turn_off_screen":   "Bildschirm während der Spiegelung ausschalten",
		"opt.stay_awake":        "Aktiv lassen",
		"opt.no_control":        "Keine Steuerung (nur Anzeige)",
		"field.bitrate":         "Bitrate",
		"field.max_fps":         "Max. FPS",
		"field.max_size":        "Max. Größe",
		"field.record_optional": "Aufzeichnen (optional)",
		"ph.record_video":       "Video in Datei aufnehmen...",

		// Camera tab
		"card.camera_source": "Kameraquelle",
		"card.recording":     "Aufnahme",
		"field.camera":       "Kamera",
		"field.resolution":   "Auflösung",
		"field.fps":          "FPS",
		"opt.high_speed":     "Hohe Geschwindigkeit (geringe Latenz)",
		"opt.torch":          "Taschenlampe",
		"ph.camera_detect":   "Kameras erkennen",
		"ph.auto":            "Auto",
		"ph.record_camera":   "Kamera in Datei aufnehmen...",

		// Wireless tab
		"card.wireless":               "WLAN (ADB über WLAN)",
		"field.device_addr":           "Geräteadresse (IP:Port)",
		"wireless.hint":               "Verbinde das Gerät über WLAN mit adb pair/connect",
		"wireless.connecting":         "Verbinden...",
		"wireless.enabling":           "Drahtloses Debugging wird aktiviert...",
		"wireless.connected_usb_hint": "Verbinde das Gerät zuerst per USB, um drahtloses Debugging zu aktivieren",
		"wireless.connected":          "Verbunden",
		"wireless.disconnected":       "Getrennt",
		"wireless.enter_addr":         "Geräteadresse eingeben",
		"wireless.no_adb":             "adb nicht gefunden",
		"wireless.enable_failed":      "Drahtloses Debugging konnte nicht aktiviert werden",
		"wireless.connect_failed":     "Verbindung fehlgeschlagen",
		"wireless.disconnect_failed":  "Trennen fehlgeschlagen",

		// Settings tab
		"card.toolchain":             "Toolchain",
		"card.appearance":            "Darstellung",
		"field.scrcpy_path":          "scrcpy-Pfad",
		"field.adb_path":             "adb-Pfad",
		"field.language":             "Sprache",
		"field.theme":                "Design",
		"theme.auto":                 "Auto",
		"theme.dark":                 "Dunkel",
		"theme.light":                "Hell",
		"ph.scrcpy_path":             "Pfad zur scrcpy-Binärdatei",
		"ph.adb_path":                "Pfad zur adb-Binärdatei",
		"settings.hint":              "Pfade werden beim Ändern automatisch gespeichert",
		"settings.saved":             "Einstellungen gespeichert",
		"settings.save_failed":       "Einstellungen konnten nicht gespeichert werden",
		"settings.restart_lang_hint": "Sprachänderungen werden nach dem Neustart übernommen",

		// About tab
		"about.version":     "Version",
		"about.desc":        "Eine grafische Oberfläche für scrcpy, das Werkzeug zum Anzeigen und Steuern von Android-Geräten auf dem Desktop.",
		"about.developer":   "Entwickler",
		"about.license":     "Lizenz",
		"about.repository":  "Repository",
		"card.tech_details": "Technische Details",
		"about.go_runtime":  "Go-Laufzeit",
		"about.platform":    "Plattform",
		"about.ui_toolkit":  "UI-Toolkit",
		"about.mcp_server":  "MCP-Server",

		// Status
		"status.active":            "Aktiv",
		"status.scrcpy_not_found":  "scrcpy nicht gefunden",
		"status.detecting_cameras": "Kameras werden erkannt...",
	},
	"pt": {
		// Tabs
		"tab.display":  "Tela",
		"tab.camera":   "Câmera",
		"tab.wireless": "Sem fio",
		"tab.settings": "Configurações",
		"tab.about":    "Sobre",

		// Common buttons and labels
		"btn.start":             "Iniciar",
		"btn.stop":              "Parar",
		"btn.save":              "Salvar",
		"btn.clear":             "Limpar",
		"btn.detect":            "Detectar",
		"btn.connect":           "Conectar",
		"btn.disconnect":        "Desconectar",
		"btn.switch_wifi":       "Mudar para Wi-Fi",
		"btn.connected_wifi":    "Conectado via Wi-Fi",
		"label.log":             "Registro",
		"label.log_placeholder": "Os registros aparecerão aqui",
		"label.no_device":       "Nenhum dispositivo conectado",

		// Display tab
		"card.options":          "Opções",
		"card.video_record":     "Gravação de vídeo",
		"opt.fullscreen":        "Tela cheia",
		"opt.turn_off_screen":   "Desligar a tela durante o espelhamento",
		"opt.stay_awake":        "Manter ativo",
		"opt.no_control":        "Sem controle (somente visualização)",
		"field.bitrate":         "Taxa de bits",
		"field.max_fps":         "FPS máx.",
		"field.max_size":        "Tamanho máx.",
		"field.record_optional": "Gravar (opcional)",
		"ph.record_video":       "Gravar vídeo em arquivo...",

		// Camera tab
		"card.camera_source": "Fonte da câmera",
		"card.recording":     "Gravação",
		"field.camera":       "Câmera",
		"field.resolution":   "Resolução",
		"field.fps":          "FPS",
		"opt.high_speed":     "Alta velocidade (baixa latência)",
		"opt.torch":          "Lanterna",
		"ph.camera_detect":   "Detectar câmeras",
		"ph.auto":            "Auto",
		"ph.record_camera":   "Gravar câmera em arquivo...",

		// Wireless tab
		"card.wireless":               "Sem fio (ADB Wi-Fi)",
		"field.device_addr":           "Endereço do dispositivo (IP:porta)",
		"wireless.hint":               "Conecte o dispositivo via Wi-Fi usando adb pair/connect",
		"wireless.connecting":         "Conectando...",
		"wireless.enabling":           "Habilitando depuração sem fio...",
		"wireless.connected_usb_hint": "Conecte o dispositivo via USB primeiro para habilitar a depuração sem fio",
		"wireless.connected":          "Conectado",
		"wireless.disconnected":       "Desconectado",
		"wireless.enter_addr":         "Digite o endereço do dispositivo",
		"wireless.no_adb":             "adb não encontrado",
		"wireless.enable_failed":      "Falha ao habilitar a depuração sem fio",
		"wireless.connect_failed":     "Falha na conexão",
		"wireless.disconnect_failed":  "Falha na desconexão",

		// Settings tab
		"card.toolchain":             "Ferramentas",
		"card.appearance":            "Aparência",
		"field.scrcpy_path":          "Caminho do scrcpy",
		"field.adb_path":             "Caminho do adb",
		"field.language":             "Idioma",
		"field.theme":                "Tema",
		"theme.auto":                 "Auto",
		"theme.dark":                 "Escuro",
		"theme.light":                "Claro",
		"ph.scrcpy_path":             "Caminho do binário scrcpy",
		"ph.adb_path":                "Caminho do binário adb",
		"settings.hint":              "Os caminhos são salvos automaticamente ao serem alterados",
		"settings.saved":             "Configurações salvas",
		"settings.save_failed":       "Falha ao salvar as configurações",
		"settings.restart_lang_hint": "Alterações de idioma entram em vigor após reiniciar",

		// About tab
		"about.version":     "Versão",
		"about.desc":        "Uma interface gráfica para o scrcpy, a ferramenta para exibir e controlar dispositivos Android na sua área de trabalho.",
		"about.developer":   "Desenvolvedor",
		"about.license":     "Licença",
		"about.repository":  "Repositório",
		"card.tech_details": "Detalhes técnicos",
		"about.go_runtime":  "Runtime do Go",
		"about.platform":    "Plataforma",
		"about.ui_toolkit":  "Toolkit de UI",
		"about.mcp_server":  "Servidor MCP",

		// Status
		"status.active":            "Ativo",
		"status.scrcpy_not_found":  "scrcpy não encontrado",
		"status.detecting_cameras": "Detectando câmeras...",
	},
	"zh": {
		// Tabs
		"tab.display":  "显示",
		"tab.camera":   "摄像头",
		"tab.wireless": "无线",
		"tab.settings": "设置",
		"tab.about":    "关于",

		// Common buttons and labels
		"btn.start":             "开始",
		"btn.stop":              "停止",
		"btn.save":              "保存",
		"btn.clear":             "清空",
		"btn.detect":            "检测",
		"btn.connect":           "连接",
		"btn.disconnect":        "断开",
		"btn.switch_wifi":       "切换到 Wi-Fi",
		"btn.connected_wifi":    "已通过 Wi-Fi 连接",
		"label.log":             "日志",
		"label.log_placeholder": "日志将显示在这里",
		"label.no_device":       "未连接设备",

		// Display tab
		"card.options":          "选项",
		"card.video_record":     "视频录制",
		"opt.fullscreen":        "全屏",
		"opt.turn_off_screen":   "投屏时关闭设备屏幕",
		"opt.stay_awake":        "保持唤醒",
		"opt.no_control":        "仅观看（无控制）",
		"field.bitrate":         "码率",
		"field.max_fps":         "最大帧率",
		"field.max_size":        "最大尺寸",
		"field.record_optional": "录制（可选）",
		"ph.record_video":       "录制视频到文件...",

		// Camera tab
		"card.camera_source": "摄像头来源",
		"card.recording":     "录制",
		"field.camera":       "摄像头",
		"field.resolution":   "分辨率",
		"field.fps":          "帧率",
		"opt.high_speed":     "高速（低延迟）",
		"opt.torch":          "手电筒",
		"ph.camera_detect":   "检测摄像头",
		"ph.auto":            "自动",
		"ph.record_camera":   "录制摄像头到文件...",

		// Wireless tab
		"card.wireless":               "无线（Wi-Fi ADB）",
		"field.device_addr":           "设备地址（IP:端口）",
		"wireless.hint":               "使用 adb pair/connect 通过 Wi-Fi 连接设备",
		"wireless.connecting":         "正在连接...",
		"wireless.enabling":           "正在启用无线调试...",
		"wireless.connected_usb_hint": "请先通过 USB 连接设备以启用无线调试",
		"wireless.connected":          "已连接",
		"wireless.disconnected":       "已断开",
		"wireless.enter_addr":         "请输入设备地址",
		"wireless.no_adb":             "未找到 adb",
		"wireless.enable_failed":      "启用无线调试失败",
		"wireless.connect_failed":     "连接失败",
		"wireless.disconnect_failed":  "断开连接失败",

		// Settings tab
		"card.toolchain":             "工具链",
		"card.appearance":            "外观",
		"field.scrcpy_path":          "scrcpy 路径",
		"field.adb_path":             "adb 路径",
		"field.language":             "语言",
		"field.theme":                "主题",
		"theme.auto":                 "自动",
		"theme.dark":                 "深色",
		"theme.light":                "浅色",
		"ph.scrcpy_path":             "scrcpy 可执行文件路径",
		"ph.adb_path":                "adb 可执行文件路径",
		"settings.hint":              "路径在修改后会自动保存",
		"settings.saved":             "设置已保存",
		"settings.save_failed":       "保存设置失败",
		"settings.restart_lang_hint": "语言更改将在重启后生效",

		// About tab
		"about.version":     "版本",
		"about.desc":        "scrcpy 的图形界面，用于在桌面上显示和控制 Android 设备。",
		"about.developer":   "开发者",
		"about.license":     "许可证",
		"about.repository":  "仓库",
		"card.tech_details": "技术详情",
		"about.go_runtime":  "Go 运行时",
		"about.platform":    "平台",
		"about.ui_toolkit":  "UI 工具包",
		"about.mcp_server":  "MCP 服务器",

		// Status
		"status.active":            "运行中",
		"status.scrcpy_not_found":  "未找到 scrcpy",
		"status.detecting_cameras": "正在检测摄像头...",
	},
}
