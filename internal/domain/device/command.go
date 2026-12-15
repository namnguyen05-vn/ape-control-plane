package device

const (
	defaultScriptType    = "shell"
	defaultScriptTimeout = 60
	maxScriptTimeout     = 600
)

// CommandAck is the gateway's acknowledgement of a device command.
type CommandAck struct {
	SerialNumber string
	CommandID    string
	Status       string
	Message      string
}

// RebootCommand schedules a reboot after DelaySeconds (0 = immediately).
type RebootCommand struct {
	SerialNumber string
	DelaySeconds uint32
}

// NewRebootCommand validates a reboot request.
func NewRebootCommand(serialNumber string, delaySeconds uint32) (RebootCommand, error) {
	if serialNumber == "" {
		return RebootCommand{}, ErrSerialRequired
	}
	return RebootCommand{SerialNumber: serialNumber, DelaySeconds: delaySeconds}, nil
}

// ScriptCommand runs a script on a device.
type ScriptCommand struct {
	SerialNumber   string
	Type           string
	Body           string
	TimeoutSeconds uint32
}

// NewScriptCommand validates a script request and applies defaults.
func NewScriptCommand(serialNumber, scriptType, body string, timeoutSeconds uint32) (ScriptCommand, error) {
	if serialNumber == "" {
		return ScriptCommand{}, ErrSerialRequired
	}
	if body == "" {
		return ScriptCommand{}, ErrScriptBodyRequired
	}
	if scriptType == "" {
		scriptType = defaultScriptType
	}
	if scriptType != "shell" && scriptType != "ucode" {
		return ScriptCommand{}, ErrScriptTypeInvalid
	}
	if timeoutSeconds == 0 {
		timeoutSeconds = defaultScriptTimeout
	}
	if timeoutSeconds > maxScriptTimeout {
		return ScriptCommand{}, ErrScriptTimeoutTooBig
	}
	return ScriptCommand{SerialNumber: serialNumber, Type: scriptType, Body: body, TimeoutSeconds: timeoutSeconds}, nil
}

// ConfigurationPush delivers a rendered uCentral configuration to a device.
type ConfigurationPush struct {
	SerialNumber  string
	Configuration []byte
}

// NewConfigurationPush validates a configuration push.
func NewConfigurationPush(serialNumber string, configuration []byte) (ConfigurationPush, error) {
	if serialNumber == "" {
		return ConfigurationPush{}, ErrSerialRequired
	}
	if len(configuration) == 0 {
		return ConfigurationPush{}, ErrConfigRequired
	}
	return ConfigurationPush{SerialNumber: serialNumber, Configuration: configuration}, nil
}

// Firmware is a firmware image available from the firmware service.
type Firmware struct {
	ID         string
	DeviceType string
	Revision   string
	URI        string
	SizeBytes  uint64
}
