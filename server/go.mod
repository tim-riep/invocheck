module github.com/tim-riep/invocheck/server

go 1.25.0

require github.com/tim-riep/invocheck v0.0.0

require (
	github.com/tim-riep/go-xslt v0.4.1 // indirect
	golang.org/x/text v0.39.0 // indirect
	gopkg.in/yaml.v3 v3.0.1
)

replace github.com/tim-riep/invocheck => ..
