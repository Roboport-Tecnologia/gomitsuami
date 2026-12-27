// A module of its own, as its GPU surface page draws with wgpu and the library
// depends on nothing.
module github.com/Roboport-Tecnologia/gomitsuami/examples/showcase

go 1.26

require github.com/Roboport-Tecnologia/gomitsuami v0.0.0

require (
	github.com/oliverbestmann/webgpu v1.38.1
	github.com/oliverbestmann/webgpu/libs-android v0.0.0-20261112101134-9fc0777bdf01 // indirect
	github.com/oliverbestmann/webgpu/libs-darwin v0.0.0-20261112101121-f12e930cb707 // indirect
	github.com/oliverbestmann/webgpu/libs-ios v0.0.0-20261112101124-0a18a0d4d894 // indirect
	github.com/oliverbestmann/webgpu/libs-linux v0.0.0-20261112101129-823eab7d2391 // indirect
	github.com/oliverbestmann/webgpu/libs-windows v0.0.0-20261112110423-e4fd7225cf83 // indirect
)

replace github.com/Roboport-Tecnologia/gomitsuami => ../..
