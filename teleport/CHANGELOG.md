# 19.1.0.2

You can now correct a mistyped Teleport proxy address in the app options until the agent first joins the cluster. Earlier versions saved the address on the first attempt, which left reinstalling as the only fix; a saved address from a failed first attempt is now discarded. After the agent has joined, changing the address still requires reinstalling, and the log names both addresses. The documentation is rewritten to focus on this app. The bundled Teleport agent remains 19.1.0.

# 19.1.0.1

Install prebuilt AMD64 and ARM64 images from GitHub Container Registry. The bundled Teleport agent remains 19.1.0.

# 19.1.0.0

Bundle Teleport 19.1.0. Upgrade the Teleport control plane before updating the app. A Docker upgrade test on ARM64 and AMD64 verified that the agent reused its identity and registered both applications without a new token.

# 19.0.3.2

Use cold backups so Home Assistant stops Teleport before archiving its identity and local database. Home Assistant starts the app again after its portion of the backup.

# 19.0.3.1

Add an internal REST status endpoint for Teleport readiness, agent restarts and the Teleport version.

# 19.0.3.0

Initial test build with Teleport 19.0.3, optional Home Assistant web and SSH applications, persistent identity and automatic retry.
