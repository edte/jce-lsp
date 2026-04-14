import * as vscode from 'vscode';
import * as path from 'path';
import * as fs from 'fs';
import * as os from 'os';
import {
  LanguageClient,
  LanguageClientOptions,
  Executable,
  ServerOptions,
} from 'vscode-languageclient/node';

let client: LanguageClient | undefined;
let statusBarItem: vscode.StatusBarItem;

export async function activate(context: vscode.ExtensionContext) {
  statusBarItem = vscode.window.createStatusBarItem(
    vscode.StatusBarAlignment.Left,
    100
  );
  statusBarItem.text = '$(loading~spin) JCE';
  statusBarItem.tooltip = 'JCE Language Server';
  statusBarItem.command = 'jce.showVersion';
  statusBarItem.show();
  context.subscriptions.push(statusBarItem);

  await startServer(context);

  context.subscriptions.push(
    vscode.commands.registerCommand('jce.restartServer', async () => {
      await stopServer();
      await startServer(context);
      vscode.window.showInformationMessage('JCE Language Server restarted.');
    }),

    vscode.commands.registerCommand('jce.toggleStrict', async () => {
      const config = vscode.workspace.getConfiguration('jce');
      const current = config.get<boolean>('server.strict', false);
      await config.update('server.strict', !current, vscode.ConfigurationTarget.Global);
      await stopServer();
      await startServer(context);
      vscode.window.showInformationMessage(
        `JCE strict diagnostics ${!current ? 'enabled' : 'disabled'}.`
      );
    }),

    vscode.commands.registerCommand('jce.showVersion', () => {
      const serverPath = findServerBinary(context);
      vscode.window.showInformationMessage(
        `JCE Language Server\nBinary: ${serverPath || 'not found'}`
      );
    })
  );

  context.subscriptions.push(
    vscode.workspace.onDidChangeConfiguration(async (e) => {
      if (
        e.affectsConfiguration('jce.server.path') ||
        e.affectsConfiguration('jce.server.verbose') ||
        e.affectsConfiguration('jce.server.strict') ||
        e.affectsConfiguration('jce.server.enableDiagnostics')
      ) {
        await stopServer();
        await startServer(context);
      }
    })
  );
}

export async function deactivate() {
  await stopServer();
}

// --- Binary lookup ---

function findServerBinary(context: vscode.ExtensionContext): string | undefined {
  const config = vscode.workspace.getConfiguration('jce');

  // 1. User-configured path
  const userPath = config.get<string>('server.path', '');
  if (userPath && fs.existsSync(userPath)) {
    return userPath;
  }

  // 2. Bundled platform binary
  const bundled = getBundledBinaryPath(context);
  if (bundled && fs.existsSync(bundled)) {
    return bundled;
  }

  // 3. PATH fallback
  return findInPath('jce-lsp');
}

function getBundledBinaryPath(context: vscode.ExtensionContext): string | undefined {
  const platform = os.platform();
  const arch = os.arch();

  let binaryName: string;
  switch (`${platform}-${arch}`) {
    case 'darwin-arm64':
      binaryName = 'jce-lsp-darwin-arm64';
      break;
    case 'darwin-x64':
      binaryName = 'jce-lsp-darwin-amd64';
      break;
    case 'linux-x64':
      binaryName = 'jce-lsp-linux-amd64';
      break;
    case 'linux-arm64':
      binaryName = 'jce-lsp-linux-arm64';
      break;
    case 'win32-x64':
      binaryName = 'jce-lsp-win-amd64.exe';
      break;
    default:
      return undefined;
  }

  return path.join(context.extensionPath, 'bin', binaryName);
}

function findInPath(name: string): string | undefined {
  const pathDirs = (process.env.PATH || '').split(path.delimiter);
  const extensions = os.platform() === 'win32' ? ['.exe', '.cmd', ''] : [''];

  for (const dir of pathDirs) {
    for (const ext of extensions) {
      const fullPath = path.join(dir, name + ext);
      if (fs.existsSync(fullPath)) {
        return fullPath;
      }
    }
  }
  return undefined;
}

// --- LSP server management ---

async function startServer(context: vscode.ExtensionContext) {
  const serverPath = findServerBinary(context);
  if (!serverPath) {
    statusBarItem.text = '$(error) JCE';
    statusBarItem.tooltip = 'jce-lsp binary not found';
    vscode.window.showErrorMessage(
      'jce-lsp binary not found. Install via `go install github.com/edte/jce-lsp@latest` or set `jce.server.path`.'
    );
    return;
  }

  // Ensure executable permission on Unix
  if (os.platform() !== 'win32') {
    try {
      fs.chmodSync(serverPath, 0o755);
    } catch {
      // ignore permission errors on read-only filesystems
    }
  }

  const config = vscode.workspace.getConfiguration('jce');
  const verbose = config.get<number>('server.verbose', 1);
  const strict = config.get<boolean>('server.strict', false);
  const enableDiag = config.get<boolean>('server.enableDiagnostics', true);

  const args: string[] = ['-verbose', String(verbose)];
  if (strict) {
    args.push('-strict');
  }
  if (!enableDiag) {
    args.push('-no-diagnostics');
  }

  const run: Executable = {
    command: serverPath,
    args,
  };
  const serverOptions: ServerOptions = {
    run,
    debug: run,
  };

  const clientOptions: LanguageClientOptions = {
    documentSelector: [{ scheme: 'file', language: 'jce' }],
    synchronize: {
      fileEvents: vscode.workspace.createFileSystemWatcher('**/*.jce'),
    },
    outputChannelName: 'JCE Language Server',
  };

  client = new LanguageClient(
    'jce',
    'JCE Language Server',
    serverOptions,
    clientOptions
  );

  try {
    await client.start();
    statusBarItem.text = '$(check) JCE';
    statusBarItem.tooltip = `JCE Language Server (${serverPath})`;
  } catch (err) {
    statusBarItem.text = '$(error) JCE';
    statusBarItem.tooltip = `Failed to start: ${err}`;
    vscode.window.showErrorMessage(`Failed to start JCE Language Server: ${err}`);
  }
}

async function stopServer() {
  if (client) {
    await client.stop();
    client = undefined;
  }
}
