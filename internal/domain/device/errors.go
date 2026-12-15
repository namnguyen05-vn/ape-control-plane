package device

import "ape-control-plane/internal/domain/apperror"

var (
	ErrSerialRequired      = apperror.Invalid("serialNumber", "serial number is required")
	ErrScriptBodyRequired  = apperror.Invalid("scriptBody", "scriptBody is required")
	ErrScriptTypeInvalid   = apperror.Invalid("scriptType", "scriptType must be one of shell, ucode")
	ErrScriptTimeoutTooBig = apperror.Invalid("timeoutSeconds", "timeoutSeconds must be at most 600")
	ErrConfigRequired      = apperror.Invalid("configuration", "configuration is required")
)
