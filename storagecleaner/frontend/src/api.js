/**
 * Wails API wrapper dan event utilities untuk Wails v3
 */

/**
 * Call a Wails service method (AppService)
 * @param {string} method - Method name (e.g., "ListDrives", "StartScan")
 * @param  {...any} args - Arguments
 * @returns {Promise<any>} Result
 */
export async function call(method, ...args) {
  try {
    // Wails v3 runtime calling convention
    // The go module bindings are available on window.wails.go.main.AppService
    if (!window.wails || !window.wails.go || !window.wails.go.main) {
      throw new Error("Wails runtime not available");
    }

    const appService = window.wails.go.main.AppService;
    if (typeof appService[method] !== "function") {
      throw new Error(`Method not found: ${method}`);
    }

    const result = await appService[method](...args);
    return result;
  } catch (error) {
    console.error(`API call failed: ${method}`, error);
    throw error;
  }
}

/**
 * Listen to a Wails event
 * @param {string} eventName - Event name (e.g., "scan:progress", "scan:done")
 * @param {function} callback - Callback function
 */
export function on(eventName, callback) {
  try {
    if (window.wails && window.wails.events) {
      window.wails.events.on(eventName, (data) => {
        callback(data);
      });
    } else if (window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn(eventName, (data) => {
        callback(data);
      });
    } else {
      console.warn(`No event system found for ${eventName}`);
    }
  } catch (error) {
    console.error(`Failed to listen to event ${eventName}:`, error);
  }
}

/**
 * Emit a custom event (internal use)
 * @param {string} eventName - Event name
 * @param {any} data - Event data
 */
export function emit(eventName, data) {
  try {
    window.dispatchEvent(
      new CustomEvent(eventName, { detail: data })
    );
  } catch (error) {
    console.error(`Failed to emit event ${eventName}:`, error);
  }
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
