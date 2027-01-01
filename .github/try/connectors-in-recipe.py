"""connectors-in-recipe.py <Containerfile>: the connectors that come with Agenity, their adapters, and which of them this platform has connected from the start,
for the platform's recipe of the workspace (docs/adr/0077 of Agenity). Does nothing when the recipe has it."""
import os, sys
P = sys.argv[1]; s = open(P).read()
def put(a, b):
    global s
    assert s.count(a) == 1, ('the platform changed the recipe: look by hand', s.count(a), a); s = s.replace(a, b)
if '/etc/agenity/connectors' not in s:
    put('COPY --from=agenity-src /src/web/ ./\n', 'COPY --from=agenity-src /src/web/ ./\nCOPY --from=agenity-src /src/connectors/ /build/connectors/\n')
    put('      -o /usr/local/bin/chepherd .\n', '      -o /usr/local/bin/chepherd .\nRUN sh scripts/adapters.sh /usr/local/lib/agenity/adapters\n')
    put('COPY --from=web-builder /build/web/dist          /app/web/dist\n', 'COPY --from=go-builder  /usr/local/lib/agenity/adapters /usr/local/lib/agenity/adapters\nCOPY --from=web-builder /build/web/dist          /app/web/dist\n')
    open(os.path.dirname(os.path.abspath(P)) + '/connected.yaml', 'w').write('version: agenity.org/v1\nkind: connected\nconnectors: [openova, iogrid]\n')
    put('# Podman storage config for rootless inside container.\n', '# What is connected from the start here. A person can switch it off.\nCOPY products/agenity/connected.yaml /etc/agenity/connectors/connected.yaml\n\n# Podman storage config for rootless inside container.\n')
    open(P, 'w').write(s)
print(s.count('COPY products/agenity/connected.yaml '), 'file of connected connectors in the recipe')
