"""gitea-in-recipe.py <Containerfile>: the program of the built-in Git server, for the platform's recipe of the workspace. Does nothing when the recipe has it."""
import sys
P = sys.argv[1]; s = open(P).read(); BEFORE = '# Non-root user for the chepherd process itself.\n'
PART = '''# The built-in Git server of Agenity, which starts it only where somebody wants it (docs/adr/0012 there).
ARG GITEA_VERSION=28.5.0
ARG GITEA_SHA256=0f42727ad4b1ead8183b4dc73e6c5163a8c95ecb4317e766e6548cd81dc2c78b
RUN curl -fsSL --retry 3 -o /usr/local/bin/gitea "https://github.com/go-gitea/gitea/releases/download/v${GITEA_VERSION}/gitea-${GITEA_VERSION}-linux-amd64" \\
 && echo "${GITEA_SHA256}  /usr/local/bin/gitea" | sha256sum -c - \\
 && chmod 755 /usr/local/bin/gitea \\
 && mkdir -p /usr/share/doc/gitea \\
 && curl -fsSL --retry 3 -o /usr/share/doc/gitea/LICENSE "https://raw.githubusercontent.com/go-gitea/gitea/v${GITEA_VERSION}/LICENSE" \\
 && gitea --version

'''
if 'GITEA_VERSION' not in s:
    assert s.count(BEFORE) == 1, 'the platform changed the recipe: look by hand'
    open(P, 'w').write(s.replace(BEFORE, PART + BEFORE))
print(open(P).read().count('ARG GITEA_VERSION='), 'gitea in the recipe')
