/**
 * Nothing about the machine that builds the app goes out with it. Two things did, also in a release:
 * its address, which React Native's plugin for Gradle writes into every app, and the paths of its
 * folders, which the compiler writes beside each check in C++.
 */
import { type ConfigPlugin, withGradleProperties, withProjectBuildGradle } from 'expo/config-plugins';

const ADDRESS = 'reactNativeDevServerIp';

// It has to stand before the first plugin: React Native's reads the whole of :app at once.
const SHORT_PATHS = `// From machine.ts: no path of the machine that builds stands in the app.
allprojects { project ->
  ["com.android.application", "com.android.library"].each { id ->
    project.plugins.withId(id) {
      def folders = [(rootDir.parentFile): "app", (gradle.gradleUserHomeDir): "gradle"]
      def kit = project.androidComponents.sdkComponents.sdkDirectory
      if (kit.isPresent()) folders[kit.get().asFile] = "android"
      def flags = folders.collect { folder, name -> "-ffile-prefix-map=\${folder.canonicalPath}=\${name}".toString() } as String[]
      project.android.defaultConfig.externalNativeBuild.cmake.cppFlags(flags)
    }
  }
}
`;

export const withNothingOfThisMachine: ConfigPlugin = (config) =>
  withProjectBuildGradle(
    withGradleProperties(config, (gradle) => {
      gradle.modResults = [...gradle.modResults.filter((one) => one.type !== 'property' || one.key !== ADDRESS), { type: 'property', key: ADDRESS, value: 'localhost' }];
      return gradle;
    }),
    (gradle) => {
      const first = /^apply plugin:/m;
      if (!first.test(gradle.modResults.contents)) throw new Error('machine.ts finds no "apply plugin:" in the build.gradle of the project');
      gradle.modResults.contents = gradle.modResults.contents.replace(first, (found) => `${SHORT_PATHS}\n${found}`);
      return gradle;
    },
  );
