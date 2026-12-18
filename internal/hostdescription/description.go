// Package hostdescription describes the host for its backups: what it is, what it needs and what is set up on it, so a
// person can compare a new server with it before a restore. Every field is chosen one by one and filled from a value
// that was read for it, never from a whole file, output or record, because the sources beside them hold secrets:
// passwords, keys, tokens, the environment of containers, the content of units and comments never reach the
// description. Reading changes nothing on the host.
package hostdescription

import (
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// Format is the format number of the description.
const Format = 1

// Description is the content of the file. A value that could not be read is left out and named in Unavailable; a list
// that was read and is empty stays as an empty list.
type Description struct {
	Format      int           `json:"format"`
	Created     time.Time     `json:"created"`
	System      System        `json:"system"`
	Hardware    Hardware      `json:"hardware"`
	Needs       Needs         `json:"needs"`
	Software    Software      `json:"software"`
	Access      Access        `json:"access"`
	Network     Network       `json:"network"`
	Qhost       Qhost         `json:"qhost"`
	Unavailable []Unavailable `json:"unavailable"`
}

// Unavailable is a value that could not be read: its path in the description and one of the reasons below, never the
// text of an error, which can hold what a foreign program printed.
type Unavailable struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// The reasons of Unavailable.
const (
	ReasonTimeout  = "timeout"
	ReasonDenied   = "denied"
	ReasonNotFound = "not-found"
	ReasonFailed   = "failed"
)

// System is the operating system and where the description comes from. OriginID tells the hosts apart (OriginID).
type System struct {
	Hostname       string        `json:"hostname,omitempty"`
	DisplayName    string        `json:"display_name,omitempty"`
	OriginID       string        `json:"origin_id,omitempty"`
	Distribution   *Distribution `json:"distribution,omitempty"`
	Architecture   string        `json:"architecture"`
	Kernel         string        `json:"kernel,omitempty"`
	Virtualization string        `json:"virtualization,omitempty"`
	SELinux        string        `json:"selinux,omitempty"`
	Timezone       string        `json:"timezone,omitempty"`
}

// Distribution is what /etc/os-release says.
type Distribution struct {
	ID       string `json:"id"`
	Like     string `json:"like,omitempty"`
	Name     string `json:"name,omitempty"`
	Version  string `json:"version,omitempty"`
	Codename string `json:"codename,omitempty"`
}

// Hardware is what the host has. SwapBytes is 0 on a host without swap.
type Hardware struct {
	CPU         *CPU         `json:"cpu,omitempty"`
	MemoryBytes *uint64      `json:"memory_bytes,omitempty"`
	SwapBytes   *uint64      `json:"swap_bytes,omitempty"`
	GPUs        []GPU        `json:"gpus,omitzero"`
	Filesystems []Filesystem `json:"filesystems,omitzero"`
}

// CPU counts the cores as the system sees them, threads included; Features are the flags of the kernel.
type CPU struct {
	Model    string   `json:"model,omitempty"`
	Cores    int      `json:"cores"`
	Features []string `json:"features"`
}

// GPU is one graphics processor.
type GPU struct {
	Name        string  `json:"name"`
	MemoryBytes *uint64 `json:"memory_bytes,omitempty"`
}

// Filesystem is a mounted real file system.
type Filesystem struct {
	Mount       string `json:"mount"`
	Type        string `json:"type"`
	TotalBytes  uint64 `json:"total_bytes"`
	UsedBytes   uint64 `json:"used_bytes"`
	FreeBytes   uint64 `json:"free_bytes"`
	InodesTotal uint64 `json:"inodes_total,omitempty"`
	InodesUsed  uint64 `json:"inodes_used,omitempty"`
}

// Needs is what the host used: the size of what the backup saves and the load from the kept history.
type Needs struct {
	// Paths are the paths of the backup that exist, Volumes the volumes of the system engine, which are part of them.
	Paths   []Size      `json:"paths,omitzero"`
	Volumes []Size      `json:"volumes,omitzero"`
	Host    *Load       `json:"host,omitempty"`
	Stacks  []StackLoad `json:"stacks,omitzero"`
}

// Size is the size of the regular files below Name, a path or the name of a volume, without what the backup leaves
// out by an absolute path; folders marked as a cache count, so it is an upper bound.
type Size struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
	Files int64  `json:"files"`
}

// Load is the load from Since to Until. A part without a value has none in the history.
type Load struct {
	Since       time.Time `json:"since"`
	Until       time.Time `json:"until"`
	CPUCores    *Values   `json:"cpu_cores,omitempty"`
	MemoryBytes *Values   `json:"memory_bytes,omitempty"`
	SwapBytes   *Values   `json:"swap_bytes,omitempty"`
}

// Values is the mean and the highest value of a quantity.
type Values struct {
	Typical float64 `json:"typical"`
	Peak    float64 `json:"peak"`
}

// StackLoad is the load of the containers of a stack together.
type StackLoad struct {
	Engine string `json:"engine"`
	Stack  string `json:"stack"`
	Load
}

// Software is what is installed and set up beside the distribution.
type Software struct {
	PackageManager string          `json:"package_manager,omitempty"`
	Engines        []Engine        `json:"docker_engines,omitzero"`
	Recipes        []Recipe        `json:"recipes,omitzero"`
	Sources        []pkgmgr.Source `json:"package_sources,omitzero"`
	Packages       []string        `json:"chosen_packages,omitzero"`
	Units          []Unit          `json:"own_units,omitzero"`
	// CronFiles are the paths of the files in /etc/cron.d and of the crontabs of the users.
	CronFiles []string `json:"cron_files,omitzero"`
}

// Engine is a Docker engine: "system" or "rootless:<user>".
type Engine struct {
	ID       string `json:"id"`
	Version  string `json:"version,omitempty"`
	Driver   string `json:"storage_driver,omitempty"`
	DataRoot string `json:"data_root,omitempty"`
}

// Recipe is a tool of the recipes of qhost that is on the host.
type Recipe struct {
	Name     string            `json:"name"`
	Status   string            `json:"status"`
	Versions map[string]string `json:"versions,omitempty"`
}

// Unit is a unit of systemd that the admin put on the host, with the state of its file and of the unit.
type Unit struct {
	Name   string `json:"name"`
	Boot   string `json:"boot,omitempty"`
	Active string `json:"active,omitempty"`
}

// Access is who may use the host.
type Access struct {
	Accounts []Account `json:"accounts,omitzero"`
	Groups   []Group   `json:"groups,omitzero"`
	SSHPorts []int     `json:"ssh_ports,omitzero"`
}

// Account is a local account.
type Account struct {
	Name         string   `json:"name"`
	UID          int      `json:"uid"`
	PrimaryGroup string   `json:"primary_group"`
	Groups       []string `json:"groups"`
	Home         string   `json:"home"`
	System       bool     `json:"system"`
	Admin        bool     `json:"admin"`
}

// Group is a local group.
type Group struct {
	Name    string   `json:"name"`
	GID     int      `json:"gid"`
	Members []string `json:"members"`
	System  bool     `json:"system"`
}

// Network is how the host is reached. Addresses are for information only: a new server has its own.
type Network struct {
	Interfaces []Interface `json:"interfaces,omitzero"`
	Firewall   *Firewall   `json:"firewall,omitempty"`
	Ports      []Port      `json:"open_ports,omitzero"`
}

// Interface is a network interface with its addresses.
type Interface struct {
	Name      string   `json:"name"`
	Addresses []string `json:"addresses"`
}

// Firewall is the firewall that leads the host.
type Firewall struct {
	Tool          string             `json:"tool"`
	DockerBackend string             `json:"docker_backend,omitempty"`
	Containers    string             `json:"containers,omitempty"`
	Rules         *firewall.RuleList `json:"rules,omitempty"`
}

// Port is a port that listens, or with the origin firewall one that the firewall opens without a listener.
type Port struct {
	Protocol string `json:"protocol"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	Origin   string `json:"origin"`
	Account  string `json:"account,omitempty"`
	Reach    string `json:"reach"`
}

// Qhost is the setup of qhost itself.
type Qhost struct {
	Version string          `json:"version"`
	Areas   map[string]bool `json:"areas,omitempty"`
	// DeployServices are the engines with a deploy service.
	DeployServices []string `json:"deploy_services,omitzero"`
	// Stations are the control stations that reach this host, ControlledHosts the addresses of the hosts that this
	// host reaches as a control station, or the machine in qrelay of one without an address.
	Stations        []Station `json:"control_stations,omitzero"`
	ControlledHosts []string  `json:"controlled_hosts,omitzero"`
}

// Station is a control station by its ID and role.
type Station struct {
	ID   string `json:"id"`
	Role string `json:"role"`
}

func accountsOf(users []hostadmin.User) []Account {
	out := make([]Account, 0, len(users))
	for _, u := range users {
		out = append(out, Account{Name: u.Name, UID: u.UID, PrimaryGroup: u.PrimaryGroup, Groups: u.Groups, Home: u.Home,
			System: u.System, Admin: u.Admin})
	}
	return out
}

func groupsOf(groups []hostadmin.Group) []Group {
	out := make([]Group, 0, len(groups))
	for _, g := range groups {
		out = append(out, Group{Name: g.Name, GID: g.GID, Members: g.Members, System: g.System})
	}
	return out
}
