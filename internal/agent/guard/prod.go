package guard

// --- aval secrets exec --env prod ------------------------------------------

// execsProd reports `aval secrets exec --env prod` (or `--env=prod`), the
// flag before the `--` that starts the command. A global flag and its value
// may come first. It allocates nothing.
func execsProd(args []string) bool {
	for i := 0; i < len(args) && i < 3; i++ {
		if args[i] != "secrets" {
			continue
		}
		if i+1 >= len(args) || args[i+1] != "exec" {
			return false
		}
		for j := i + 2; j < len(args) && args[j] != "--"; j++ {
			if args[j] == "--env=prod" || args[j] == "--env" && j+1 < len(args) && args[j+1] == "prod" {
				return true
			}
		}
		return false
	}
	return false
}
