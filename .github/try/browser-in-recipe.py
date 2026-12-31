"""browser-in-recipe.py <Containerfile>: what a browser needs for the checks (docs/adr/0058 of Agenity), for the platform's recipe of the workspace. Does nothing when the recipe has it.
base.py makes a layer of its own of what stands between the two marks."""
import sys
P = sys.argv[1]; s = open(P).read(); NEXT = 'COPY --from=go-builder  /usr/local/bin/chepherd'
PART = '''# own layer: browser
# For the checks of a project that drives a browser: the libraries of Chromium, Xvfb (a display that nobody sees) and
# letters to draw with. The browser itself is not here: Agenity fetches the version that the project names.
RUN apt-get update && apt-get install -y --no-install-recommends \\
    libasound2 libatk-bridge2.0-0 libatk1.0-0 libatspi2.0-0 libcairo2 libcups2 libdbus-1-3 libdrm2 libgbm1 \\
    libglib2.0-0 libnspr4 libnss3 libpango-1.0-0 libwayland-client0 libx11-6 libxcb1 libxcomposite1 libxdamage1 \\
    libxext6 libxfixes3 libxkbcommon0 libxrandr2 \\
    xvfb \\
    fonts-liberation fonts-noto-color-emoji libfontconfig1 libfreetype6 \\
    && rm -rf /var/lib/apt/lists/* \\
    && command -v Xvfb
# end of the layer
'''
if 'xvfb' not in s:
    assert s.count(NEXT) == 1, 'the platform changed the recipe: look by hand'
    open(P, 'w').write(s.replace(NEXT, PART + NEXT))
print(open(P).read().count('    xvfb \\\n'), 'display in the recipe')
