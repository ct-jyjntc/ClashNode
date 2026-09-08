import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import type { WebDavSettings } from "../shared/types";
import { zipDirectory, unzipToDirectory } from "./archive";
import { getHomeDir } from "./paths";

function remoteBase(settings: WebDavSettings) {
  const base = settings.url.replace(/\/+$/, "");
  const p = (settings.path || "/ClashNode").replace(/\/+$/, "");
  return `${base}${p.startsWith("/") ? p : `/${p}`}`;
}

function curlAuth(settings: WebDavSettings) {
  // Credentials go through stdin as a curl config file so the password never
  // appears in the process argument list (ps output).
  return ["-K", "-"];
}

function curlAuthInput(settings: WebDavSettings) {
  // curl -K format; escape quotes/backslashes in credentials
  const esc = (s: string) => s.replace(/\\/g, "\\\\").replace(/"/g, '\\"');
  return `user = "${esc(settings.username)}:${esc(settings.password)}"\n`;
}

function run(cmd: string, args: string[], cwd?: string, stdinData?: string) {
  return new Promise<{ code: number; stdout: string; stderr: string }>(
    (resolve) => {
      const child = spawn(cmd, args, {
        cwd,
        windowsHide: true,
      });
      let stdout = "";
      let stderr = "";
      child.stdout?.on("data", (b) => {
        stdout += b.toString();
      });
      child.stderr?.on("data", (b) => {
        stderr += b.toString();
      });
      child.on("error", (e) => {
        resolve({ code: 1, stdout, stderr: e.message });
      });
      child.on("close", (code) => {
        resolve({ code: code ?? 1, stdout, stderr });
      });
      if (stdinData != null && child.stdin) {
        child.stdin.write(stdinData);
        child.stdin.end();
      }
    },
  );
}

export async function webdavUploadBackup(settings: WebDavSettings) {
  if (!settings.url) throw new Error("WebDAV URL is empty");
  const home = getHomeDir();
  const tmp = path.join(os.tmpdir(), `clashnode-webdav-${Date.now()}.zip`);
  await zipDirectory(home, tmp);

  const remoteDir = remoteBase(settings);
  const remote = `${remoteDir}/clashnode-backup.zip`;
  const auth = curlAuthInput(settings);
  await run("curl", ["-sS", "-X", "MKCOL", ...curlAuth(settings), remoteDir], undefined, auth);
  const up = await run("curl", [
    "-sS",
    "-f",
    "-T",
    tmp,
    ...curlAuth(settings),
    remote,
  ], undefined, auth);
  try {
    fs.unlinkSync(tmp);
  } catch {
    /* ignore */
  }
  if (up.code !== 0) {
    throw new Error(up.stderr || up.stdout || "WebDAV upload failed");
  }
  return remote;
}

export async function webdavDownloadBackup(settings: WebDavSettings) {
  if (!settings.url) throw new Error("WebDAV URL is empty");
  const remote = `${remoteBase(settings)}/clashnode-backup.zip`;
  const tmp = path.join(
    os.tmpdir(),
    `clashnode-webdav-restore-${Date.now()}.zip`,
  );
  const dl = await run("curl", [
    "-sS",
    "-f",
    "-o",
    tmp,
    ...curlAuth(settings),
    remote,
  ], undefined, curlAuthInput(settings));
  if (dl.code !== 0) {
    throw new Error(dl.stderr || "WebDAV download failed");
  }
  const home = getHomeDir();
  await unzipToDirectory(tmp, home);
  try {
    fs.unlinkSync(tmp);
  } catch {
    /* ignore */
  }
  return true;
}

export async function webdavTest(settings: WebDavSettings) {
  if (!settings.url) throw new Error("WebDAV URL is empty");
  const target = settings.url.replace(/\/+$/, "");
  const res = await run("curl", [
    "-sS",
    "-o",
    "/dev/null",
    "-w",
    "%{http_code}",
    "-X",
    "PROPFIND",
    "-H",
    "Depth: 0",
    ...curlAuth(settings),
    target,
  ], undefined, curlAuthInput(settings));
  const code = res.stdout.trim();
  if (res.code !== 0 && !code) throw new Error(res.stderr || "curl failed");
  if (code === "401" || code === "403") {
    throw new Error(`WebDAV auth failed (HTTP ${code})`);
  }
  return { ok: true, httpStatus: code };
}
