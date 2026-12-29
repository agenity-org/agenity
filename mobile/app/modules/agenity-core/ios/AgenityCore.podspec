Pod::Spec.new do |s|
  s.name = 'AgenityCore'
  s.version = '1.0.0'
  s.summary = 'The line of the phone app to its Agenity'
  s.homepage = 'https://github.com/agenity-org/agenity'
  s.license = 'Apache-2.0'
  s.author = 'agenity-org'
  s.source = { git: '' }
  s.platforms = { ios: '17.0' }
  s.swift_version = '5.9'
  s.static_framework = true
  s.dependency 'ExpoModulesCore'
  s.vendored_frameworks = 'Core.xcframework' # made by ../../../scripts/core.sh
  s.libraries = 'resolv'
  s.pod_target_xcconfig = { 'DEFINES_MODULE' => 'YES' }
  s.source_files = '*.swift'
end
