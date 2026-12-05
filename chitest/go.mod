// A separate module, so chi never gets into peel's go.mod and users of peel
// never download it. Run its tests from this folder: go test ./...
module github.com/supanygga/peel/chitest

go 1.27

require (
	github.com/go-chi/chi/v5 v5.5.0
	github.com/stretchr/testify v1.12.1
	github.com/supanygga/peel v0.0.0
)

require go.yaml.in/yaml/v3 v3.0.5 // indirect

replace github.com/supanygga/peel => ../
