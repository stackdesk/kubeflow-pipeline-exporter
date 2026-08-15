# Security

This exporter is intended to run **in-cluster** with read-only Kubernetes RBAC and unauthenticated HTTP access to the internal `ml-pipeline` API.

Please do **not** expose `/metrics` on the public internet without authentication (network policy, ingress auth, or a service mesh). Metrics include pipeline, run, and namespace names.

## Reporting a vulnerability

Open a private GitHub security advisory on this repository, or email the maintainer listed on the GitHub profile. Please include:

- Affected version / commit
- Impact (information disclosure, DoS via scrape, RBAC bypass, etc.)
- A minimal reproduction if possible

Do not file a public issue for unreleased vulnerabilities.
