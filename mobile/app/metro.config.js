const { getDefaultConfig } = require('expo/metro-config');
const { resolve } = require('node:path');

// What is worked out the same way on the page and on the phone stands once, in web/src/lib.
const config = getDefaultConfig(__dirname);
config.watchFolders = [resolve(__dirname, '../../web/src/lib')];
config.resolver.nodeModulesPaths = [resolve(__dirname, 'node_modules')];
module.exports = config;
