---
title: Settings
order: 6
keywords: [platform, settings, window, search, sections, instance]
screens: ["platform"]
---
# Settings

Settings opens as a window over the page you are on, and closing it leads back to that page as you left it. It stands at the lower end of the sidebar. Its sections are Appearance and General for this device, and Host, Schedule, Host channels, Storage and Areas for the whole host. The settings of the deploy service instances (Credentials, Maintenance window, Notifications, Webhooks, Backups and Limits) stand in Deployment.

- {search} finds a setting in every section by its name, its hint or a value it offers, and Host channels and Storage by what they are for.
- {up} and {down} move between the sections and between the fields, {pageup} and {pagedown} show the section above and below. {enter} opens a section or the list of a field.
- Each section says at its top when a change takes effect: at once in Appearance and General, after {save} in Host, Schedule and Areas. A change that waits is marked, with the value before it beside it. {save} saves those of every section.
- Host channels and Storage hold a list with its actions as buttons above it. Each action asks for itself, so there is nothing to save.
- {back} closes the window. Where changes wait, it asks first.
- {yes} confirms a question and {no} cancels. {enter} gives the default answer, which is Cancel. After a declined or failed change its input is still there.

Every change to the host asks first. When it needs root, a further question follows before it runs.
A secret you type is never shown again.
