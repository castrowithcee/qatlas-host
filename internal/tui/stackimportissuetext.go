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
	stackimport.BlockSpace: {
		"There is not enough free space for the data of the archive: the import takes at most half of the free space of a disk.",
		"Free space on the disk, or name a folder on another one.",
		"Es ist nicht genug Platz für die Daten des Archivs frei: Der Import nimmt höchstens die Hälfte des freien Platzes eines Datenträgers.",
		"Schaffe Platz auf dem Datenträger oder nenne einen Ordner auf einem anderen."},
}

// importDetailCodes are the blocks whose service words say something particular, which the preview shows besides its own.
var importDetailCodes = map[string]bool{
	control.StackImportNameTaken: true, control.StackImportFolder: true, stackimport.BlockUnreadable: true,
	stackimport.BlockProjectName: true, stackimport.BlockVolumeName: true, stackimport.BlockSpace: true,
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
