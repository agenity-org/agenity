const { getDefaultConfig } = require('expo/metro-config');
const { resolve } = require('node:path');

// What is worked out the same way on the page and on the phone stands once, in web/src/lib, and what both say in web/src/words.
const config = getDefaultConfig(__dirname);
config.watchFolders = ['lib', 'words'].map((folder) => resolve(__dirname, '../../web/src', folder));
config.resolver.nodeModulesPaths = [resolve(__dirname, 'node_modules')];
module.exports = config;
