package identity

// Permission is a capability checked by application use cases.
type Permission string

// Built-in capability constants checked by application use cases.
const (
	PermAll             Permission = "*"
	PermUsersRead       Permission = "users:read"
	PermUsersManage     Permission = "users:manage"
	PermHierarchyRead   Permission = "hierarchy:read"
	PermHierarchyWrite  Permission = "hierarchy:write"
	PermDevicesRead     Permission = "devices:read"
	PermDevicesWrite    Permission = "devices:write"
	PermDevicesCommand  Permission = "devices:command"
	PermProfilesRead    Permission = "profiles:read"
	PermProfilesWrite   Permission = "profiles:write"
	PermFirmwaresRead   Permission = "firmwares:read"
	PermProvidersRead   Permission = "providers:read"
	PermProvidersWrite  Permission = "providers:write"
	PermProvidersLock   Permission = "providers:lock"
	PermProvidersDelete Permission = "providers:delete"
	PermTenantsRead     Permission = "tenants:read"
	PermTenantsWrite    Permission = "tenants:write"
	PermTenantsLock     Permission = "tenants:lock"
	PermTenantsDelete   Permission = "tenants:delete"
	PermPlansRead       Permission = "plans:read"
)
