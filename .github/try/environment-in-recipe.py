"""environment-in-recipe.py <Containerfile>: what every agent has to know about the platform, for the platform's recipe of the workspace. Does nothing when the recipe has it."""
import os, shutil, sys
P = sys.argv[1]; s = open(P).read(); BEFORE = '# Podman storage config for rootless inside container.\n'
HERE = os.path.dirname(os.path.abspath(__file__))
if '/etc/agenity/environment.md' not in s:
    assert s.count(BEFORE) == 1, 'the platform changed the recipe: look by hand'
    shutil.copy(HERE + '/environment.md', os.path.dirname(P) + '/environment.md')
    open(P, 'w').write(s.replace(BEFORE, '# What every agent hears about this platform (docs/adr/0014 of Agenity).\nCOPY products/agenity/environment.md /etc/agenity/environment.md\n\n' + BEFORE))
print(open(P).read().count('COPY products/agenity/environment.md '), 'text about the platform in the recipe')
