module github.com/eneso/s9s-agent

go 1.23.0

require (
	github.com/BurntSushi/toml v1.6.0
	github.com/eneso/s9s-core v0.0.0
	google.golang.org/grpc v1.67.1
	google.golang.org/protobuf v1.35.1
)

require (
	golang.org/x/net v0.30.0 // indirect
	golang.org/x/sys v0.26.0 // indirect
	golang.org/x/text v0.19.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20241021214115-324edc3d5d38 // indirect
)

replace github.com/eneso/s9s-core => ../s9s-core
