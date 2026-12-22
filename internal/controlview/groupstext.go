package controlview

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the groups of the Control area.
const (
	textKeyCtlGroup       kittui.TextID = "key.ctlgroup"
	textKeyCtlGroupRename kittui.TextID = "key.ctlgrouprename"

	textCtlNoGroup kittui.TextID = "control.nogroup"
	textCtlFGroup  kittui.TextID = "control.f.group"

	textTitleCtlGroup        kittui.TextID = "title.ctlgroup"
	textTitleCtlGroupRename  kittui.TextID = "title.ctlgrouprename"
	textLeadCtlGroup         kittui.TextID = "lead.ctlgroup"
	textLeadCtlGroupRename   kittui.TextID = "lead.ctlgrouprename"
	textFieldCtlGroup        kittui.TextID = "field.ctlgroup"
	textHintCtlGroup         kittui.TextID = "hint.ctlgroup"
	textFieldCtlGroupNew     kittui.TextID = "field.ctlgroupnew"
	textFieldCtlGroupRename  kittui.TextID = "field.ctlgrouprename"
	textHintCtlGroupName     kittui.TextID = "hint.ctlgroupname"
	textCtlGroupNone         kittui.TextID = "ctlgroup.none"
	textCtlGroupNew          kittui.TextID = "ctlgroup.new"
	textProblemCtlGroupName  kittui.TextID = "problem.ctlgroupname"
	textProblemCtlGroupTaken kittui.TextID = "problem.ctlgrouptaken"

	textAskCtlGroupSet    kittui.TextID = "ask.ctlgroupset"
	textAskCtlGroupClear  kittui.TextID = "ask.ctlgroupclear"
	textAskCtlGroupRename kittui.TextID = "ask.ctlgrouprename"
	textWhatCtlGroup      kittui.TextID = "what.ctlgroup"
	textCtlGroupFailed    kittui.TextID = "ctlgroup.failed"
)

func controlGroupsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyCtlGroup: "group", textKeyCtlGroupRename: "rename group",
		textCtlNoGroup: "Without a group", textCtlFGroup: "Group",

		textTitleCtlGroup: "Group of the host", textTitleCtlGroupRename: "Rename group",
		textLeadCtlGroup: "A group only orders the list of this control station. It is never sent to the host and gives nobody a right. " +
			"A group exists as long as a host belongs to it.",
		textLeadCtlGroupRename: "The new name counts for every host of the group. Only the list of this control station changes.",
		textFieldCtlGroup:      "Group", textHintCtlGroup: "Choose a group, no group, or a new group.",
		textFieldCtlGroupNew: "Name of the new group", textFieldCtlGroupRename: "New name",
		textHintCtlGroupName: "1 to 40 characters, without characters that do not print.",
		textCtlGroupNone:     "no group", textCtlGroupNew: "a new group",
		textProblemCtlGroupName:  "The name needs 1 to 40 characters, none of them a control character.",
		textProblemCtlGroupTaken: "Another group already has this name.",

		textAskCtlGroupSet:    "Put the host %s into the group %s?",
		textAskCtlGroupClear:  "Take the host %s out of its group?",
		textAskCtlGroupRename: "Rename the group %s to %s?",
		textWhatCtlGroup:      "This only changes how this control station orders its list. Nothing is sent to any host.",
		textCtlGroupFailed:    "The group was not changed",
	}
}

func controlGroupsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyCtlGroup: "Gruppe", textKeyCtlGroupRename: "Gruppe umbenennen",
		textCtlNoGroup: "Ohne Gruppe", textCtlFGroup: "Gruppe",

		textTitleCtlGroup: "Gruppe des Hosts", textTitleCtlGroupRename: "Gruppe umbenennen",
		textLeadCtlGroup: "Eine Gruppe ordnet nur die Liste dieser Leitstelle. Sie geht nie an den Host und gibt niemandem ein Recht. " +
			"Eine Gruppe besteht, solange ihr ein Host zugeordnet ist.",
		textLeadCtlGroupRename: "Der neue Name gilt für jeden Host der Gruppe. Es ändert sich nur die Liste dieser Leitstelle.",
		textFieldCtlGroup:      "Gruppe", textHintCtlGroup: "Wähle eine Gruppe, keine Gruppe oder eine neue Gruppe.",
		textFieldCtlGroupNew: "Name der neuen Gruppe", textFieldCtlGroupRename: "Neuer Name",
		textHintCtlGroupName: "1 bis 40 Zeichen, keine nicht druckbaren Zeichen.",
		textCtlGroupNone:     "keine Gruppe", textCtlGroupNew: "eine neue Gruppe",
		textProblemCtlGroupName:  "Der Name braucht 1 bis 40 Zeichen, keines davon ein Steuerzeichen.",
		textProblemCtlGroupTaken: "Eine andere Gruppe heißt schon so.",

		textAskCtlGroupSet:    "Den Host %s in die Gruppe %s setzen?",
		textAskCtlGroupClear:  "Den Host %s aus seiner Gruppe nehmen?",
		textAskCtlGroupRename: "Die Gruppe %s in %s umbenennen?",
		textWhatCtlGroup:      "Das ändert nur, wie diese Leitstelle ihre Liste ordnet. An keinen Host wird etwas gesendet.",
		textCtlGroupFailed:    "Die Gruppe wurde nicht geändert",
	}
}
