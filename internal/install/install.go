// Package install knows where the official install guides of the programs mctl runs are.
package install

const (
	awsCLIGuide = "https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html"
	pluginDocs  = "https://docs.aws.amazon.com/systems-manager/latest/userguide/"
)

// Guide returns the address of the install guide for bin on goos, or "" when there is none.
func Guide(bin, goos string) string {
	switch bin {
	case "aws":
		return awsCLIGuide
	case "session-manager-plugin":
		return pluginGuide(goos)
	}
	return ""
}

func pluginGuide(goos string) string {
	switch goos {
	case "windows":
		return pluginDocs + "install-plugin-windows.html"
	case "darwin":
		return pluginDocs + "install-plugin-macos-overview.html"
	}
	return pluginDocs + "install-plugin-linux-overview.html"
}
