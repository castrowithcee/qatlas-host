---
title: Welcome
order: 1
keywords: [areas, help, search]
---
# Welcome

The interface has a main point for each job on the host. Deployment and Control appear only while their area is switched on: Deployment under Settings > Areas, Control with `sudo qhost area on control`. All others are always there.

- Overview shows how the host is doing.
- Host manages the machine: users, groups, folders, services, updates, its journal of changes and the control stations that may reach it.
- Security shows what protects the host and fixes it: an assessment, the SSH login, the firewall, unusual activity and the first setup.
- Backups holds the targets of the backups and the regular backup of the host.
- Monitoring shows the system log in plain words and warns when disk, memory or CPU run short.
- Software installs and sets up tools from recipes and shows which domain leads to which app.
- Network shows your own VPN, the VPN clients and the addresses of the host.
- Deployment rolls out the stacks: stacks, changes to commit, runs, containers and proposals, then the settings of the deploy service.
- Control shows the hosts this host is coupled to, when it is a control station.
- Settings, at the lower end of the sidebar, holds what applies to the whole host and this device, such as language, schedule, storage and areas. It opens as a window over the page you are on, with a search over all its sections, and {back} leads back to that page.

- {command}, {menu} and {keys} open the same window, the action overview. Type the name of a main point, a page, a section of the settings or a command, and {enter} goes there or runs it. Every command is either `go`, which only opens something such as a main point, a page or a view, or `do`, which triggers or switches something. The prefix is optional when you type: `go ` or `do ` before the text limits the commands to that kind, and the bare name finds as before. `go` also opens every page from any screen, such as `go deployment credentials` or `go host users`, and every section of the settings, such as `go settings general`. A command that does not act here says where it does.
- The sidebar at the left holds the main points, and their pages fold out below them. Settings has no pages there, as its sections stand in its window. {up} and {down} move the mark, {left} and {right} fold and unfold a main point, and {enter} shows the marked page. The focus stays on the sidebar: {next} or {enter} once more leads into the page, and {back} leads from the page back to the sidebar. A click shows a page, and the wheel scrolls the sidebar.
- {sidebar} collapses the sidebar to a strip of icons and expands it, as does the button at its lower end. On the strip, {enter} or {right} on a main point opens the list of its pages. Drag the line beside the sidebar to set its width. Width and state are kept on this device. Below 100 columns only the strip stands, and {sidebar} lays the names over the page until you choose one or close them with {back} or a click beside them.
- The detail of a stack stands under Deployment > Stacks, with its pages as sections: {enter} opens it in Stacks, {stackdetail} in Containers and Runs.
- {help} or {help.f9} opens the help of the screen. Back closes it and returns to the screen you left.
- {help.outline} opens the overview and {search} the search.
- The actions of a page stand in the bar at the top, where a click runs one. Many carry an icon, chosen with Icons in Settings > Appearance. The bar breaks into further rows where the width does not hold them. In a small window buttons show their icon alone or drop out, and the action overview ({keys}) lists them.
- In lists and tables a click marks a row and a double click opens it. In the Overview one click opens.
- A right click, a click with Alt or a long press on an entry of a list, a table or the file browser marks it and opens its context menu with the actions that act on it now. Each of them stands in the action overview ({keys}) too. Settings > General switches the right click off for a terminal or multiplexer with a menu of its own; the other two ways stay.
- With the mouse on, what a click would act on is highlighted under the pointer, and a tooltip beside it says what the click does and names its key. Settings > General switches the tooltips off.
- A framed card at the top of a page asks you to act or says that the page is incomplete. The title says what is, the text what to do, and a button runs the action of the page that solves it, with the same question as the key it names. The most severe card is open, the others show their title. {up} from the first row of a list, or {down} in a page of text, marks a card, {enter} or a click on its title folds it. A card stays until its cause is gone. In a low window the cards close first, so a list keeps its rows.
- A short notice at the lower right says what happened. Warnings and errors also stay in the messages ({messages}), whose number stands among the states.

The header shows the name of the product and the running version of Qatlas Host. The states, the number of messages, the load of the host and the note on a newer release stand in the status bar in the last line, or in the header when Settings > Appearance puts the status at the top. A state asks for a reaction, and a click on it opens the page where you deal with it. When a newer stable release exists, a note says "Update <newer>", and a click on it starts the self-update like {update}. The interface looks for it at start and then at most once a day, in the background and without a message when it fails, has no network or is a development build. Turn the check off in Settings > General or with the environment variable `QHOST_NO_UPDATE_CHECK=1`, which wins.

{keys}, {keys.f4} or {keys.ctrlspace} opens the action overview. Under This screen it explains the keys of the screen in a sentence each, under Everywhere the keys that act on every screen. Its search is active at once, so what you type narrows the list and finds pages and commands too, and {back} closes it. {help.f9}, {keys.f4} and {keys.ctrlspace} also work inside a text field, where the question mark and the letter are typed as characters.
