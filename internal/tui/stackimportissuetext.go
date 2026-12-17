package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// importIssueTexts are the words of each code of a block of the import: the reason and the fix, English then German. A
// code this version does not know shows the words of the service.
var importIssueTexts = map[string][4]string{
	control.StackImportNotSystem: {
		"The stack ran in a rootless engine, and only stacks of the system engine are imported.",
		"Export the stack from the system engine.",
		"Der Stack lief in einer Rootless-Engine, und nur Stacks der System-Engine werden importiert.",
		"Exportiere den Stack aus der System-Engine."},
	control.StackImportNameTaken: {
		"A stack of this name exists already on this host.",
		"Remove or rename the other stack first.",
		"Einen Stack mit diesem Namen gibt es auf diesem Host schon.",
		"Entferne den anderen Stack zuerst oder benenne ihn um."},
	control.StackImportRemoving: {
		"The removal of a stack of this name did not finish.",
		"Finish the removal of the stack first.",
		"Das Entfernen eines Stacks mit diesem Namen ist nicht zu Ende gegangen.",
		"Bringe das Entfernen des Stacks zuerst zu Ende."},
	control.StackImportProject: {
		"The container engine has containers, networks or volumes of a Compose project of this name.",
		"Look at them, and remove them when they are no longer needed.",
		"Die Container-Engine hat Container, Netze oder Volumes eines Compose-Projekts mit diesem Namen.",
		"Sieh sie dir an und entferne sie, wenn sie nicht mehr gebraucht werden."},
	control.StackImportVolume: {
		"The container engine has a volume of the same name as one of the stack.",
		"Remove or rename that volume first.",
		"Die Container-Engine hat schon ein Volume mit dem Namen eines Volumes des Stacks.",
		"Entferne dieses Volume zuerst oder benenne es um."},
	control.StackImportFolder: {
		"The folder cannot be the folder of a stack source, for example because it overlaps one that is in use.",
		"Name another folder that does not overlap one that is in use.",
		"Der Ordner kann nicht der Ordner einer Stack-Quelle sein, zum Beispiel weil er sich mit einem benutzten überschneidet.",
		"Nenne einen anderen Ordner, der sich nicht mit einem benutzten überschneidet."},
	control.StackImportArchitecture: {
		"An image of the stack exists, but not for the architecture of this host.",
		"Use an archive of a stack whose images exist for this architecture.",
		"Ein Image des Stacks gibt es, aber nicht für die Architektur dieses Hosts.",
		"Nimm ein Archiv eines Stacks, dessen Images es für diese Architektur gibt."},
	control.MoveRootStack: {
		"The source is one stack in its root folder, so no second stack fits into it.",
		"Choose a source whose folder holds no compose file at its root, or import the stack as a source of its own.",
		"Die Quelle ist ein einzelner Stack in ihrem Wurzelordner, darum passt kein zweiter Stack hinein.",
		"Wähle eine Quelle, deren Ordner keine Compose-Datei an der Wurzel hat, oder importiere den Stack als eigene Quelle."},
	control.MoveSourceUnreadable: {
		"The stacks of the source cannot be read, so nobody can tell whether the new stack fits.",
		"Repair the source first, or import the stack as a source of its own.",
		"Die Stacks der Quelle lassen sich nicht lesen, darum lässt sich nicht sagen, ob der neue Stack passt.",
		"Repariere zuerst die Quelle oder importiere den Stack als eigene Quelle."},
	control.MoveTargetName: {
		"The name of the stack cannot be the name of a folder in a source.",
		"Import the stack as a source of its own.",
		"Der Name des Stacks kann nicht der Name eines Ordners in einer Quelle sein.",
		"Importiere den Stack als eigene Quelle."},
	control.MoveTargetExists: {
		"A folder of the name of the stack exists in the source already, or nobody can tell that it does not.",
		"Rename or remove the folder in the source, or import the stack as a source of its own.",
		"Ein Ordner mit dem Namen des Stacks besteht in der Quelle schon, oder es lässt sich nicht sagen, dass es ihn nicht gibt.",
		"Benenne den Ordner in der Quelle um oder entferne ihn, oder importiere den Stack als eigene Quelle."},
	control.MoveTargetOverlaps: {
		"The folder of the stack would overlap the stack folder of another source.",
		"Choose another source, or import the stack as a source of its own.",
		"Der Ordner des Stacks würde sich mit dem Stack-Ordner einer anderen Quelle überschneiden.",
		"Wähle eine andere Quelle oder importiere den Stack als eigene Quelle."},
	control.MoveProjectName: {
		"The stack would get another Compose project name in the source, and it would not find its volumes.",
		"Import the stack as a source of its own, in a folder that is called like the stack.",
		"Der Stack bekäme in der Quelle einen anderen Compose-Projektnamen und fände seine Volumes nicht.",
		"Importiere den Stack als eigene Quelle, in einem Ordner, der wie der Stack heißt."},
	control.MoveAbsoluteBind: {
		"A bind mount names a path inside the old folder of the stack as an absolute path, which does not lead into the folder in the source.",
		"Change the path to a relative one such as ./data on the old host and export the stack again, or import it as a source of its own.",
		"Ein Bind-Mount nennt einen Pfad im alten Ordner des Stacks als absoluten Pfad, der nicht in den Ordner in der Quelle führt.",
		"Ändere den Pfad auf dem alten Host in einen relativen wie ./data und exportiere den Stack erneut, oder importiere ihn als eigene Quelle."},
	control.MoveSecretsInEnv: {
		"The .env of the stack holds values of secrets, and a source with a remote would publish them with the commit.",
		"Move these keys from .env to secrets.env on the old host, which is never versioned, then export the stack again, or import it into a source without a remote.",
		"Die .env des Stacks enthält Werte von Geheimnissen, und eine Quelle mit Remote würde sie mit dem Commit veröffentlichen.",
		"Verschiebe diese Schlüssel auf dem alten Host aus der .env in die secrets.env, die nie versioniert wird, und exportiere den Stack erneut, oder importiere ihn in eine Quelle ohne Remote."},
	control.StackImportSettings: {
		"The source has a settings file for a stack of this name already.",
		"Remove the file from the source, or import the stack as a source of its own.",
		"Die Quelle hat schon eine Einstellungsdatei für einen Stack mit diesem Namen.",
		"Entferne die Datei aus der Quelle oder importiere den Stack als eigene Quelle."},
	control.StackImportIgnored: {
		"The ignore rules of the source leave out what the import has to commit.",
		"Change the .gitignore of the source, or import the stack as a source of its own.",
		"Die Ignorier-Regeln der Quelle lassen aus, was der Import committen muss.",
		"Ändere die .gitignore der Quelle oder importiere den Stack als eigene Quelle."},
	control.StackImportSource: {
		"The source cannot take a commit now, for example because its remote cannot be fetched or an operation of Git is open in it.",
		"Make the source ready first: finish the open operation, or bring it up to date, then read the preview again.",
		"Die Quelle kann jetzt keinen Commit aufnehmen, zum Beispiel weil sich ihr Remote nicht abrufen lässt oder in ihr ein Git-Vorgang offen ist.",
		"Mache die Quelle zuerst bereit: Schließe den offenen Vorgang ab oder bringe sie auf den neuesten Stand, und lies die Vorschau dann erneut."},
	stackimport.BlockUnreadable: {
		"qhost cannot read the stack of the archive well enough to tell what it does.",
		"Repair the stack on the old host and export it again.",
		"qhost kann den Stack des Archivs nicht gut genug lesen, um zu sagen, was er tut.",
		"Repariere den Stack auf dem alten Host und exportiere ihn erneut."},
	stackimport.BlockProjectName: {
		"In this folder the stack would get another Compose project name, and it would not find its volumes.",
		"Name the folder like the stack, or fix the project name in its compose files or .env.",
		"In diesem Ordner bekäme der Stack einen anderen Compose-Projektnamen und fände seine Volumes nicht.",
		"Gib dem Ordner den Namen des Stacks oder korrigiere den Projektnamen in seinen Compose-Dateien oder in der .env."},
	stackimport.BlockFolderThere: {
		"The folder exists already, and the import makes the folder itself so that it can take everything back.",
		"Name a folder that does not exist, or remove this one.",
		"Der Ordner besteht schon, und der Import legt den Ordner selbst an, damit er alles zurücknehmen kann.",
		"Nenne einen Ordner, den es nicht gibt, oder entferne diesen."},
	stackimport.BlockVolumeName: {
		"The stack would not find its data, since its volumes have other names than in the archive.",
		"Export the stack again on the old host.",
		"Der Stack fände seine Daten nicht, weil seine Volumes andere Namen haben als im Archiv.",
		"Exportiere den Stack auf dem alten Host erneut."},
	stackimport.BlockSystemPath: {
		"A system path that the stack mounts is not on this host, and Docker would make an empty folder there.",
		"Make the path on this host, or remove the mount on the old host and export the stack again.",
		"Ein Systempfad, den der Stack einbindet, fehlt auf diesem Host, und Docker legte dort einen leeren Ordner an.",
		"Lege den Pfad auf diesem Host an oder entferne die Einbindung auf dem alten Host und exportiere den Stack erneut."},
	stackimport.BlockSpace: {
		"There is not enough free space for the data of the archive: the import takes at most half of the free space of a disk.",
		"Free space on the disk, or name a folder on another one.",
		"Es ist nicht genug Platz für die Daten des Archivs frei: Der Import nimmt höchstens die Hälfte des freien Platzes eines Datenträgers.",
		"Schaffe Platz auf dem Datenträger oder nenne einen Ordner auf einem anderen."},
	stackimport.BlockPortTaken: {
		"A port that the stack publishes is taken on this host already, so the stack could not start.",
		"Stop what uses the port, or change the port on the old host and export the stack again.",
		"Ein Port, den der Stack veröffentlicht, ist auf diesem Host schon belegt, darum könnte der Stack nicht starten.",
		"Beende, was den Port benutzt, oder ändere den Port auf dem alten Host und exportiere den Stack erneut."},
}

// importDetailCodes are the blocks whose service words say something particular, which the preview shows besides its own.
var importDetailCodes = map[string]bool{
	control.StackImportNameTaken: true, control.StackImportFolder: true, stackimport.BlockUnreadable: true,
	stackimport.BlockProjectName: true, control.MoveProjectName: true, control.StackImportSource: true, control.MoveSourceUnreadable: true, control.MoveAbsoluteBind: true, stackimport.BlockVolumeName: true, stackimport.BlockSpace: true,
}

// importImageStates are the words of the state of an image.
var importImageStates = map[string]kittui.TextID{
	control.ImageLocal: textImportImageLocal, control.ImageAvailable: textImportImageAvailable,
	control.ImageOther: textImportImageOther, control.ImageUnknown: textImportImageUnknown,
}

func importIssueID(code, part string) kittui.TextID {
	return kittui.TextID("stackimport.issue." + code + "." + part)
}

// importIssueWords are the texts of importIssueTexts in the language lang, 0 English and 1 German.
func importIssueWords(lang int) map[kittui.TextID]string {
	t := make(map[kittui.TextID]string, 2*len(importIssueTexts))
	for code, w := range importIssueTexts {
		t[importIssueID(code, "reason")], t[importIssueID(code, "fix")] = w[2*lang], w[2*lang+1]
	}
	return t
}
