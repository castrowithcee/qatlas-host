---
title: Blocked addresses
order: 12
keywords: [bans, blocked addresses, unban, lift ban, fail2ban, crowdsec, jail, scenario, range, sudo, firewall]
screens: ["security/firewall/bans"]
---
# Blocked addresses

The second section of Firewall lists the addresses that fail2ban and, where it is installed, CrowdSec block on this host right now. An address that is blocked cannot get through the firewall.

Each row shows the tool, the jail (fail2ban) or the scenario (CrowdSec) that blocked the address, the address, when the block began and when it ends. CrowdSec does not tell when a block began, so that column shows a dash. A block without an end says so. Only the blocks of this host are listed, not the shared block list that CrowdSec receives from its central service.

The list is read from the host service without root. An administrator in the group `qhost` may read it. {reload} reads it again. Above the list the section says what is wrong with a tool: it is not installed, it is not running, Qatlas Host has no read key that CrowdSec accepts, or the vault that holds the key is locked. It also says when fail2ban and CrowdSec both run, because both can block the same address, and lifting the block in one leaves the block of the other.

- {unban} lifts the block of the marked address, after a question. The question shows the exact command, and {yes} runs it with sudo. sudo asks for your password on the terminal itself, the interface never sees it. For fail2ban the block ends in that jail only. For CrowdSec every block of exactly that address ends, also one from the shared block list. The change is in the journal on Host > Changes and can be undone there, which blocks the address again. An address that keeps failing to log in can be blocked again.
- A range of addresses from CrowdSec has no key to lift it. Qatlas Host lifts single addresses only, because lifting a range would also lift other blocks inside it. The section names the reason and the command for a range: `sudo cscli decisions delete --range`.

The Assessment shows the number of blocked addresses, and {showbans} leads from there to this list. The same list is in `qhost software bans`, and `sudo qhost software unban` lifts a block.

Details: `qhost software bans --help`, `qhost software unban --help`.
