export namespace types {
	
	export class Settings {
	    basePort: number;
	    mode: string;
	    refreshHours: number;
	    enableProbe: boolean;
	    probeMinutes: number;
	    dnsMode: string;
	    startAtLogin: boolean;
	    minimizeToTray: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.basePort = source["basePort"];
	        this.mode = source["mode"];
	        this.refreshHours = source["refreshHours"];
	        this.enableProbe = source["enableProbe"];
	        this.probeMinutes = source["probeMinutes"];
	        this.dnsMode = source["dnsMode"];
	        this.startAtLogin = source["startAtLogin"];
	        this.minimizeToTray = source["minimizeToTray"];
	    }
	}
	export class Subscription {
	    id: string;
	    name: string;
	    url: string;
	    ua: string;
	    lastFetch: number;
	    lastStatus: string;
	    userInfo: string;
	    intervalHours: number;
	    nodeCount: number;
	
	    static createFrom(source: any = {}) {
	        return new Subscription(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.url = source["url"];
	        this.ua = source["ua"];
	        this.lastFetch = source["lastFetch"];
	        this.lastStatus = source["lastStatus"];
	        this.userInfo = source["userInfo"];
	        this.intervalHours = source["intervalHours"];
	        this.nodeCount = source["nodeCount"];
	    }
	}
	export class PortView {
	    port: number;
	    nodeId: string;
	    name: string;
	    country: string;
	    countryCode: string;
	    flag: string;
	    protocol: string;
	    server: string;
	    exitIp: string;
	    exitCountry: string;
	    latencyMs: number;
	    probeMs: number;
	    state: string;
	    err?: string;
	
	    static createFrom(source: any = {}) {
	        return new PortView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.port = source["port"];
	        this.nodeId = source["nodeId"];
	        this.name = source["name"];
	        this.country = source["country"];
	        this.countryCode = source["countryCode"];
	        this.flag = source["flag"];
	        this.protocol = source["protocol"];
	        this.server = source["server"];
	        this.exitIp = source["exitIp"];
	        this.exitCountry = source["exitCountry"];
	        this.latencyMs = source["latencyMs"];
	        this.probeMs = source["probeMs"];
	        this.state = source["state"];
	        this.err = source["err"];
	    }
	}
	export class AppState {
	    running: boolean;
	    kernelVersion: string;
	    nodeCount: number;
	    countryCount: number;
	    hiddenCount: number;
	    portCount: number;
	    probing: boolean;
	    probeAt: number;
	    ports: PortView[];
	    subscriptions: Subscription[];
	    settings: Settings;
	    lastError: string;
	
	    static createFrom(source: any = {}) {
	        return new AppState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.kernelVersion = source["kernelVersion"];
	        this.nodeCount = source["nodeCount"];
	        this.countryCount = source["countryCount"];
	        this.hiddenCount = source["hiddenCount"];
	        this.portCount = source["portCount"];
	        this.probing = source["probing"];
	        this.probeAt = source["probeAt"];
	        this.ports = this.convertValues(source["ports"], PortView);
	        this.subscriptions = this.convertValues(source["subscriptions"], Subscription);
	        this.settings = this.convertValues(source["settings"], Settings);
	        this.lastError = source["lastError"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ImportResult {
	    imported: number;
	    skipped: number;
	    failed: number;
	    errors: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.imported = source["imported"];
	        this.skipped = source["skipped"];
	        this.failed = source["failed"];
	        this.errors = source["errors"];
	    }
	}
	
	

}

export namespace version {
	
	export class Asset {
	    name: string;
	    url: string;
	    size: number;
	    contentType: string;
	    digest: string;
	
	    static createFrom(source: any = {}) {
	        return new Asset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.url = source["url"];
	        this.size = source["size"];
	        this.contentType = source["contentType"];
	        this.digest = source["digest"];
	    }
	}
	export class CheckResult {
	    current: string;
	    latest: string;
	    hasUpdate: boolean;
	    url: string;
	    notes: string;
	    publishedAt: string;
	    assets: Asset[];
	    checkedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new CheckResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.latest = source["latest"];
	        this.hasUpdate = source["hasUpdate"];
	        this.url = source["url"];
	        this.notes = source["notes"];
	        this.publishedAt = source["publishedAt"];
	        this.assets = this.convertValues(source["assets"], Asset);
	        this.checkedAt = source["checkedAt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Status {
	    state: string;
	    progress: number;
	    message: string;
	    downloaded: number;
	    total: number;
	    check?: CheckResult;
	    updatedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.progress = source["progress"];
	        this.message = source["message"];
	        this.downloaded = source["downloaded"];
	        this.total = source["total"];
	        this.check = this.convertValues(source["check"], CheckResult);
	        this.updatedAt = source["updatedAt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

