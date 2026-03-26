package processor

import (
	"github.com/jtsunne/planbuilder/pkg/config"
)

// buildCreatePlanPrompt loads the create_plan prompt template and replaces variables.
func buildCreatePlanPrompt(cfg *config.Config, configDir, description, progressFile string) (string, error) {
	tmpl, err := config.LoadPrompt("create_plan", configDir)
	if err != nil {
		return "", err
	}

	return config.ReplaceVariables(tmpl, map[string]string{
		"PLAN_DESCRIPTION": description,
		"PROGRESS_FILE":    progressFile,
		"OUTPUT_DIR":       cfg.OutputDir,
	}), nil
}

// buildVerifyPlanPrompt loads the verify_plan prompt template and injects the plan content.
func buildVerifyPlanPrompt(cfg *config.Config, configDir, planContent string) (string, error) {
	tmpl, err := config.LoadPrompt("verify_plan", configDir)
	if err != nil {
		return "", err
	}

	return config.ReplaceVariables(tmpl, map[string]string{
		"PLAN_CONTENT": planContent,
	}), nil
}

// buildFixPlanPrompt loads the fix_plan prompt template and injects the plan content and codex findings.
func buildFixPlanPrompt(cfg *config.Config, configDir, planContent, codexFindings string) (string, error) {
	tmpl, err := config.LoadPrompt("fix_plan", configDir)
	if err != nil {
		return "", err
	}

	return config.ReplaceVariables(tmpl, map[string]string{
		"PLAN_CONTENT":   planContent,
		"CODEX_FINDINGS": codexFindings,
	}), nil
}

// prependRevisionFeedback prepends user revision feedback to the create plan prompt
// so that Claude considers the feedback in the next iteration.
func prependRevisionFeedback(prompt, feedback string) string {
	if feedback == "" {
		return prompt
	}
	return "USER REVISION FEEDBACK:\n" + feedback + "\n\n" + prompt
}
