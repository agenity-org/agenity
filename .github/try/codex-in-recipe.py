"""codex-in-recipe.py <Containerfile>: Codex, for ChatGPT subscriptions, for the platform's recipe of the workspace. Does nothing when the recipe has it.
base.py makes a layer of its own of what stands between the two marks."""
import os, sys
P = sys.argv[1]; s = open(P).read(); NEXT = 'COPY --from=go-builder  /usr/local/bin/chepherd'
PART = """# own layer: codex
# Codex of OpenAI, for agents on a ChatGPT subscription (docs/adr/0021 of Agenity).
ARG CODEX_VERSION=%s
RUN npm install -g "@openai/codex@${CODEX_VERSION}" \\
 && ln -sf /opt/node/bin/codex /usr/local/bin/codex \\
 && npm cache clean --force \\
 && HOME=/tmp/try codex --version \\
 && rm -rf /tmp/try
# end of the layer
""" % os.environ['CODEX']
if 'CODEX_VERSION' not in s:
    assert s.count(NEXT) == 1, 'the platform changed the recipe: look by hand'
    open(P, 'w').write(s.replace(NEXT, PART + NEXT))
print(open(P).read().count('ARG CODEX_VERSION='), 'codex in the recipe')
