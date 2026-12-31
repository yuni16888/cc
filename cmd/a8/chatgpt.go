package main

// GetPackagesByPackageFamily reports a required buffer when there are entries.
// Never treat an unsupported API, access denial or ambiguous result as absence.
func chatGPTRegistration(code uintptr, count uint32) string {
	const insufficientBuffer = 122 // Win32 ERROR_INSUFFICIENT_BUFFER
	switch {
	case count > 0 && (code == 0 || code == insufficientBuffer):
		return "installed"
	case code == 0 && count == 0:
		return "missing"
	default:
		return "unknown"
	}
}

// Microsoft Store manifests: ChatGPT (9PLM9XGG6VKS, formerly Codex)
// and ChatGPT Classic (9NT1R1C2HH7J). A family identifies a desktop
// registration only; neither proves that Codex CLI is available.
func detectChatGPTFamilies(check func(string) string) string {
	status := "missing"
	for _, family := range []string{"OpenAI.Codex_2p2nqsd0c76g0", "OpenAI.ChatGPT-Desktop_2p2nqsd0c76g0"} {
		switch check(family) {
		case "installed":
			return "installed"
		case "missing":
			continue
		default:
			status = "unknown"
		}
	}
	return status
}
