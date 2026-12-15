package identity

// Permission is a capability checked by application use cases.
type Permission string

const (
	PermAll            Permission = "*"
	PermUsersRead      Permission = "users:read"
	PermUsersManage    Permission = "users:manage"
	PermHierarchyRead  Permission = "hierarchy:read"
	PermHierarchyWrite Permission = "hierarchy:write"
	PermDevicesRead    Permission = "devices:read"
	PermDevicesWrite   Permission = "devices:write"
	PermDevicesCommand Permission = "devices:command"
	PermProfilesRead   Permission = "profiles:read"
	PermProfilesWrite  Permission = "profiles:write"
	PermFirmwaresRead  Permission = "firmwares:read"
)
