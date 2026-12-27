---
title: "3. Compare the old server with this one"
order: 23
keywords: [compare, conflicts, plan, choice]
screens: [backups/whole/compare]
---
# 3. Compare the old server with this one

{enter} compares what the old server needed with what this one has. The findings are possible conflicts or notes. None of them locks a step.

Below them the plan names each part of the host. {choose} turns parts on and off, and {yes} takes the plan over: the later steps then start from your choice, also in a new login. You can still tick or untick single entries in each step.

Until you leave Qatlas Host, the later steps show the conflicts that matter for them. Same on the command line: `sudo qhost backup compare`.
