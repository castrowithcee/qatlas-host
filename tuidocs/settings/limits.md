---
title: Limits for new stacks
order: 6
keywords: [limit, new stacks, max-stacks, max-new, instance, held back]
screens: ["deployment/limits", "title:title.stacklimits", "title:title.stacklimits.set"]
---
# Limits for new stacks

Two limits protect the host against a repository that brings in too many stacks. This page shows them for every deploy service, with the default and the highest value, how many stacks the service knows and how many new ones it holds back.

- Stacks in total counts the stacks of the service over all its sources.
- New stacks at once counts the new stacks of one fetch, together with those still held back.

When new stacks go over one of the limits, none of them starts until you decide in Deployment > Stacks. Known stacks always keep running, also when a limit is set below their number.

- {edit} opens the form with both limits. {save} asks with the old and the new values, {back} discards the changes. When stacks are held back, the question says how many of them start with the new limits. {yes} runs it and {no} cancels.
- {instance} chooses the instance where several services exist.
- {reload} reads the limits again.

Without root the change runs through sudo. A deploy service of an older version has no limits to set, and the page says so.

Details: `qhost help sources`, `man qhost-stack-limits`.
