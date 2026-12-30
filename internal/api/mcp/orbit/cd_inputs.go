package orbit

type versionComponentFields struct {
	Name               string                         `json:"name"`
	Image              string                         `json:"image"`
	ArtifactRegistryId *string                        `json:"artifact_registry_id,omitempty"`
	ArtifactId         *string                        `json:"artifact_id,omitempty"`
	Command            string                         `json:"command,omitempty"`
	Env                []componentEnvFields           `json:"env,omitempty"`
	Endpoints          []componentEndpointFields      `json:"endpoints,omitempty"`
	Mounts             []componentMountFields         `json:"mounts,omitempty"`
	Dependencies       []componentDependencyFields    `json:"dependencies,omitempty"`
	Healthcheck        *componentHealthcheckFields    `json:"healthcheck,omitempty"`
	Resources          *componentResourcesFields      `json:"resources,omitempty"`
	PullPolicy         string                         `json:"pull_policy"`
	RestartPolicy      *string                        `json:"restart_policy"`
	Tmpfs              []componentTmpfsFields         `json:"tmpfs,omitempty"`
	Ulimits            []componentUlimitFields        `json:"ulimits,omitempty"`
	Devices            []componentDeviceRequestFields `json:"devices,omitempty"`
	Entrypoint         string                         `json:"entrypoint,omitempty"`
	User               *string                        `json:"user,omitempty"`
	GroupAdd           []string                       `json:"group_add,omitempty"`
}

type componentEnvFields struct {
	Key   string `json:"key"`
	Value string `json:"value,omitempty"`
}

type componentEndpointFields struct {
	Protocol      string  `json:"protocol"`
	ContainerPort int     `json:"container_port"`
	Mode          string  `json:"mode"`
	BindAddress   *string `json:"bind_address,omitempty"`
	ListenPort    *int    `json:"listen_port,omitempty"`
	Entrypoint    *string `json:"entrypoint,omitempty"`
	PathPrefix    *string `json:"path_prefix,omitempty"`
}

type componentMountFields struct {
	SourceType       string  `json:"source_type"`
	Source           string  `json:"source"`
	Target           string  `json:"target"`
	ReadOnly         bool    `json:"read_only,omitempty"`
	Content          *string `json:"content,omitempty"`
	SourceIsHostPath bool    `json:"source_is_host_path,omitempty"`
	IgnoreIfExists   bool    `json:"ignore_if_exists,omitempty"`
	Mode             string  `json:"mode,omitempty"`
	Shared           bool    `json:"shared,omitempty"`
}

type componentDependencyFields struct {
	Name      string `json:"name"`
	Condition string `json:"condition"`
}

type componentHealthcheckFields struct {
	TestMode      string  `json:"test_mode,omitempty"`
	Test          string  `json:"test,omitempty"`
	Interval      *string `json:"interval,omitempty"`
	Timeout       *string `json:"timeout,omitempty"`
	Retries       *int    `json:"retries,omitempty"`
	StartPeriod   *string `json:"start_period,omitempty"`
	StartInterval *string `json:"start_interval,omitempty"`
	Disabled      bool    `json:"disabled,omitempty"`
}

type componentResourcesFields struct {
	LimitCpus         *string `json:"limit_cpus,omitempty"`
	LimitMemory       *string `json:"limit_memory,omitempty"`
	ReservationCpus   *string `json:"reservation_cpus,omitempty"`
	ReservationMemory *string `json:"reservation_memory,omitempty"`
}

type componentTmpfsFields struct {
	Target    string `json:"target"`
	SizeBytes int64  `json:"size_bytes"`
	Mode      string `json:"mode"`
}

type componentUlimitFields struct {
	Name string `json:"name"`
	Soft int64  `json:"soft"`
	Hard int64  `json:"hard"`
}

type componentDeviceRequestFields struct {
	Driver       string   `json:"driver"`
	Count        string   `json:"count"`
	Capabilities []string `json:"capabilities"`
}

type serviceEnvFields struct {
	Key   string `json:"key"`
	Value string `json:"value,omitempty"`
}

type serviceComponentOverlayUpdateFields struct {
	Env           []serviceComponentEnvOverlayFields      `json:"env,omitempty"`
	Mounts        []serviceComponentMountOverlayFields    `json:"mounts,omitempty"`
	Resources     *serviceComponentResourceOverlayFields  `json:"resources,omitempty"`
	Endpoints     []serviceComponentEndpointOverlayFields `json:"endpoints,omitempty"`
	Entrypoint    *string                                 `json:"entrypoint,omitempty"`
	Command       *string                                 `json:"command,omitempty"`
	PullPolicy    *string                                 `json:"pull_policy,omitempty"`
	RestartPolicy *string                                 `json:"restart_policy,omitempty"`
	User          *string                                 `json:"user,omitempty"`
	GroupAdd      *serviceComponentGroupAddFields         `json:"group_add,omitempty"`
}

type serviceComponentGroupAddFields struct {
	Values []string `json:"values"`
}

type serviceComponentEnvOverlayFields struct {
	Key   string  `json:"key"`
	Value *string `json:"value,omitempty"`
	State string  `json:"state"`
}

type serviceComponentMountOverlayFields struct {
	Source           *string `json:"source,omitempty"`
	State            string  `json:"state"`
	Target           string  `json:"target"`
	SourceIsHostPath *bool   `json:"source_is_host_path,omitempty"`
	Content          *string `json:"content,omitempty"`
	Mode             *string `json:"mode,omitempty"`
	IgnoreIfExists   *bool   `json:"ignore_if_exists,omitempty"`
	ReadOnly         *bool   `json:"read_only,omitempty"`
}

type serviceComponentResourceOverlayFields struct {
	LimitCpus         *string `json:"limit_cpus,omitempty"`
	LimitMemory       *string `json:"limit_memory,omitempty"`
	ReservationCpus   *string `json:"reservation_cpus,omitempty"`
	ReservationMemory *string `json:"reservation_memory,omitempty"`
	State             string  `json:"state"`
}

type serviceComponentEndpointOverlayFields struct {
	Protocol      string  `json:"protocol"`
	ContainerPort int     `json:"container_port"`
	Mode          *string `json:"mode,omitempty"`
	BindAddress   *string `json:"bind_address,omitempty"`
	ListenPort    *int    `json:"listen_port,omitempty"`
	Entrypoint    *string `json:"entrypoint,omitempty"`
	PathPrefix    *string `json:"path_prefix,omitempty"`
	State         string  `json:"state"`
}
