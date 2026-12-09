package cli

// areaShortHelp is the short form of the commands about the purpose areas of the host.
var areaShortHelp = map[string]string{
	"area": `A purpose area is a part of qhost that only some hosts need. There are two: deploy, with the stacks, runs, containers and the settings of the deploy service instances, and control, the control station that shows the hosts this host is coupled to.

- Off only hides the area in the interface. No service is stopped, nothing is removed, and a deploy service that stays set up keeps deploying on its schedule.
- On shows it again; for deploy on a host without a deploy service it names the setup, sudo qhost deploy-service setup.
- Without a choice deploy is on when a deploy service or an instance for a rootless engine is set up, else off. Control is never detected: it is on only after sudo qhost area on control.
- The choice is the file /etc/qhost/areas.json. on and off need sudo; show needs none. See 'qhost help areas'.

Example:
  qhost area show`,

	"area show": `show prints whether each purpose area is on or off and whether the file or the default decides.

- A host without a file is the normal case; a file that cannot be used is named in the warning and the default applies.
- It runs without sudo for an administrator in the group qhost.

Example:
  qhost area show`,

	"area on": `on shows a purpose area again. The area is deploy or control.

- It writes /etc/qhost/areas.json and needs sudo. A file that cannot be used is never overwritten.
- For deploy without a set up deploy service the result names the setup: sudo qhost deploy-service setup.

Example:
  sudo qhost area on control`,

	"area off": `off hides a purpose area. The area is deploy or control.

- It only hides: no service is stopped and nothing is removed, so a set up deploy service keeps deploying on its schedule.
- It writes /etc/qhost/areas.json and needs sudo. A file that cannot be used is never overwritten.

Example:
  sudo qhost area off control`,
}
