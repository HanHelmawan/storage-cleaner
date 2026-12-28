/**
 * Wails API wrapper dan event utilities untuk Wails v3
 *
 * Wails v3 tidak menyediakan global `window.wails.go...` seperti v2.
 * Pemanggilan service memakai binding TypeScript yang di-generate
 * (frontend/bindings), dan event memakai Events dari @wailsio/runtime.
 */

import { Events } from "@wailsio/runtime";
import { AppService } from "../bindings/storagecleaner/index.js";

/**
 * Call a Wails service method (AppService)
 * @param {string} method - Method name (e.g., "ListDrives", "StartScan")
 * @param  {...any} args - Arguments
 * @returns {Promise<any>} Result
 */
export async function call(method, ...args) {
  const fn = AppService[method];
  if (typeof fn !== "function") {
    throw new Error(`Method not found: ${method}`);
  }
  return await fn(...args);
}

/**
 * Listen to a Wails event
 * @param {string} eventName - Event name (e.g., "scan:progress", "scan:done")
 * @param {function} callback - Callback menerima payload event (event.data)
 */
export function on(eventName, callback) {
  Events.On(eventName, (event) => {
    callback(event.data);
  });
}

/**
 * Convenience wrappers untuk common API calls
 */

export async function listDrives() {
  return call("ListDrives");
}

export async function startScan(opts) {
  return call("StartScan", opts);
}

export async function cancelScan() {
  return call("CancelScan");
}

export async function getResults(opts = {}) {
  return call("GetResults", opts);
}

export async function openInExplorer(itemID) {
  return call("OpenInExplorer", itemID);
}

export async function getTestMode() {
  return call("GetTestMode");
}
