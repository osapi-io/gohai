// This testdata is a module of its own, so the zip of the gohai module
// leaves it out. Its files copy the paths of a real host, such as
// /sys/bus/pci/devices/0000:00:01.0, and the module proxy refuses a zip
// that holds a path with ":". The tests read it from the repository.
module github.com/osapi-io/gohai/pkg/gohai/collectors/packages/testdata
