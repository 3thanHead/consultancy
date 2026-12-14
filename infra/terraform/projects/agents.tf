# The agents' Gemini project (consultancy-agents-960073, #531) is no longer
# managed here: the agents use open-weight models on the home lab first
# (#310), so the project is deleted by hand (#539). These blocks drop it from
# state without destroying anything; delete them once the project is gone
# and a plan shows no changes. A deleted project's ID can't be reused, so
# Gemini needs a new unbilled project if it comes back.

removed {
  from = google_project.agents
  lifecycle {
    destroy = false
  }
}

removed {
  from = google_project_service.agents
  lifecycle {
    destroy = false
  }
}

removed {
  from = google_project_iam_member.admins_agents_keys
  lifecycle {
    destroy = false
  }
}
