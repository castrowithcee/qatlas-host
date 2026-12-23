package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of a proposal to give another device of a control station access to the host.
const (
	textPropKindDevice    kittui.TextID = "prop.kind.device"
	textDeviceName        kittui.TextID = "prop.device.name"
	textDeviceFingerprint kittui.TextID = "prop.device.fingerprint"
	textDeviceRole        kittui.TextID = "prop.device.role"
	textDeviceBy          kittui.TextID = "prop.device.by"
	textDeviceKeys        kittui.TextID = "prop.device.keys"
	textDeviceKeysNone    kittui.TextID = "prop.device.keysnone"
	textDeviceKeysFor     kittui.TextID = "prop.device.keysfor"
	textDeviceRisk        kittui.TextID = "prop.device.risk"
	textDeviceAlone       kittui.TextID = "prop.device.alone"
	textBatchDevice       kittui.TextID = "batch.device"
)

func proposalDeviceEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindDevice:    "device access",
		textDeviceName:        "device",
		textDeviceFingerprint: "key fingerprint",
		textDeviceRole:        "role",
		textDeviceBy:          "proposed by",
		textDeviceKeys:        "backup keys",
		textDeviceKeysNone:    "not kept by this device",
		textDeviceKeysFor:     "kept, encrypted to %s",
		textDeviceRisk: "This gives another device access to this host: %s, with the role %s, proposed by the control station %s. " +
			"Approve it only when the new device itself shows the key fingerprint %s.",
		textDeviceAlone: "The access of a device is decided on its own, not together with other proposals.",
		textBatchDevice: "not included, the access of a device is decided one at a time",
	}
}

func proposalDeviceGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindDevice:    "Gerätezugang",
		textDeviceName:        "Gerät",
		textDeviceFingerprint: "Fingerabdruck",
		textDeviceRole:        "Rolle",
		textDeviceBy:          "vorgeschlagen von",
		textDeviceKeys:        "Backup-Schlüssel",
		textDeviceKeysNone:    "von diesem Gerät nicht verwahrt",
		textDeviceKeysFor:     "verwahrt, verschlüsselt für %s",
		textDeviceRisk: "Das gibt einem weiteren Gerät Zugang zu diesem Host: %s, mit der Rolle %s, vorgeschlagen von der Control station %s. " +
			"Gib es nur frei, wenn das neue Gerät selbst den Fingerabdruck %s zeigt.",
		textDeviceAlone: "Über den Zugang eines Geräts wird einzeln entschieden, nicht zusammen mit anderen Vorschlägen.",
		textBatchDevice: "nicht enthalten, über den Zugang eines Geräts wird einzeln entschieden",
	}
}
