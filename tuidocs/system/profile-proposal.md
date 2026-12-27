---
title: Proposed profile
order: 14
keywords: [proposal, profile, control station, layer, approve, leave out, administrator, ssh, firewall, confirm, result]
screens: ["title:title.profileoffer", "title:title.profileofferapprove", "title:title.profileofferdone"]
---
# Proposed profile

A control station can propose a profile for one layer of this host. Nothing is assigned and nothing changes until you approve it here. A profile is always decided on its own, never together with other proposals.

## Proposal

The sheet shows the reason, the control station, the state and the profile word for word.

- {up} and {down} scroll.
- {yes} compares the host with the profile through sudo. It changes nothing and goes on to the approval.
- {no}, {back} and {enter} close the sheet.

## Approval

The sheet shows the profile, what it replaces at its layer, the wanted state of the host afterwards and every change with its exact commands. A change that decides who gets into this host is marked in red.

- {next} marks the next change and shows it, shift+tab the one before.
- {toggle} leaves the marked change out or takes it back in, as a click on its line does. The first press only shows it when it is out of sight.
- {up}, {down} and the mouse wheel scroll.
- {yes} assigns the profile and runs the ticked changes one after the other, each with its own entry under Host > Changes. When one creates an administrator, a form asks for the initial password twice first, and a last question follows.
- {no}, {back} and {enter} cancel. Nothing is changed.

SSH and the firewall come after everything else. A change that is taken back unless a new login confirms it runs as the last one, and only one of that kind runs: the others wait and are marked [-]. The first change that fails ends the run, and what ran before it stays.
If the proposal, a profile of this host or a change is not what you saw, nothing runs. The sheet then shows the new state and says so.

## Result

The sheet says for each change whether it was matched, failed or stays open, with the entry of the journal that takes it back. A change with a time limit names the command that confirms it from a new login.

- {choose} opens Settings > Profiles, which compares the host again and offers what is left.
- {no}, {back} and {enter} close the sheet.

The control station learns only how many changes were matched and how many differences are open.

Details: `qhost help proposals`, `qhost help profiles`.
