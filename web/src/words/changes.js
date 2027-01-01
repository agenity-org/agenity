// What an agent changed in its folder, and what lies there. It is for a person who does not know git: a commit is a saved version here, to push is to send.
const count = (n, one, many) => (n === 1 ? `1 ${one}` : `${n} ${many}`);
const and = (names) => new Intl.ListFormat('en', { style: 'long' }).format(names).replace(/, and /, ' and ');

export default {
  choose: 'Choose an agent above to see its changes.',
  noAgent: 'No agent yet. Start one to see its changes here.',
  what: 'the files',
  asOf: (time) => `As of ${time}`,
  allFiles: 'All files',
  packing: 'Packing …',
  downloadAll: 'Download all',
  download: 'Download',
  refresh: 'Refresh',

  // Why there is nothing
  start: 'Start the agent to see its changes.',
  startFiles: 'Start the agent to see its files.',
  startDownload: 'Start the agent to download its files.',
  fileGone: 'This file is not there any more. Refresh the list.',
  agentGone: 'This agent is not there any more.',
  tooLong: 'This took too long and was stopped. Try again.',
  pageNotShown: 'This page is not written in a way that can be shown here.',
  pictureNotShown: 'This picture cannot be shown.', // it stands in HTML
  notShown: (why) => (why ? `The changes cannot be shown: ${why}` : 'The changes cannot be shown. Try again.'),
  noLine: 'Agenity does not answer. Try again.',
  notDownloaded: (why) => `It could not be downloaded: ${why}.`,
  brokeOff: 'The download broke off. Try again.',
  code: (n) => `code ${n}`,
  noVersions: 'The folder of this agent keeps no versions, so there is no list of its changes.',
  missing: (file, agent, others) => `“${file}” does not lie in the folder of ${agent}${others ? '. It can still lie with somebody else of this project' : ' any more, or not yet'}.`,

  // The files
  files: 'Files',
  changedFiles: 'Changed files',
  is: { new: 'new', gone: 'gone', changed: 'changed' },
  lies: (n) => (n ? `${count(n, 'file lies', 'files lie')} in this folder.` : 'No file lies in this folder yet.'),
  firstNew: 'There is no saved version yet. Everything here is new.',
  firstNone: 'There is no saved version yet, and nothing to save.',
  changed: (n) => (n ? `${count(n, 'file', 'files')} changed since the last saved version.` : 'Nothing changed since the last saved version.'),
  own: (agent, lies) => `${agent} works without a repository, so there are no saved versions to compare with.${lies ? ' “Download all” saves the files on your computer.' : ' What it makes will stand here.'}`,
  askSave: (sends) => `Ask the agent to save${sends ? ' and send' : ''} its work, so that nothing is lost.`,
  who: (names, own) => `${and(names)} work in this folder. The list shows what they all ${own ? 'made' : 'changed'}.`,
  elsewhere: 'What others of this project make lies in a copy of their own until they hand it over:',
  folder: 'another project in a folder of its own',
  moreFiles: (n) => `And ${count(n, 'more file', 'more files')} that this list leaves out.`,
  allHere: (n) => (n === 1 ? 'The file in this folder' : `All ${n} files in this folder`),
  showAll: (n) => `Show all ${n} files`,
  moreHere: (n) => `And ${count(n, 'more file', 'more files')} that this list leaves out. “Download all” has them.`,

  // The saved versions
  unsent: 'Saved versions that are not sent',
  noPlace: 'The saved versions are only here. This folder has no place to send them to.',
  notCounted: 'It could not be found out which saved versions are not sent yet.',
  allSent: 'Every saved version is sent.',
  notSent: (n) => `${versions(n)} ${n === 1 ? 'is' : 'are'} not sent yet.`,
  notNoted: (n, branch) => `${versions(n)} may not be sent yet. This folder keeps no note of what was sent${branch ? ` for “${branch}”` : ''}. Ask the agent whether it sent them.`,
  saveThem: '“Download all” saves the files on your computer.',
  askSend: 'Ask the agent to send its work, so that nothing is lost. If you connected the account after the agent had started, restart the agent first.',
  noTitle: 'without a title',
  older: 'And older ones that this list leaves out.',

  // One file
  whatStands: 'What stands in the file',
  whatChanged: 'What changed in the file',
  ways: 'How to see this file',
  preview: 'Preview',
  lines: 'Code',
  difference: 'What changed',
  line: (n) => `Line ${n}`,
  link: 'This is a link. The lines say where it leads.',
  rights: 'Whether this file can be run as a program has changed.',
  binary: 'This file is not text, or it is too big to show here.',
  empty: 'This file is empty.',
  cut: 'Only a part is shown. The rest is too long for this page.',
  asBefore: 'This file is as in the last saved version now. Refresh the list.',
  chooseChanged: 'Choose a file to see what changed in it.',
  chooseFile: 'Choose a file to read it.',
  tooBig: 'This file is too big for a preview. Download it to see it.',
  cannot: (why) => `It cannot be shown: ${why}.`,
  looks: (path) => `How ${path} looks`,
  nothingRuns: 'This is how the page looks. Nothing runs in it here: buttons and links do nothing, and parts can be missing. To try it out, download it.',
};

function versions(n) { return n > 1000 ? 'More than 1000 saved versions' : count(n, 'saved version', 'saved versions'); }
