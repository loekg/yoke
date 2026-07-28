export namespace main {
	
	export class UploadConflict {
	    key: string;
	    name: string;
	    size: number;
	    remoteSize: number;
	    remoteModified: string;
	
	    static createFrom(source: any = {}) {
	        return new UploadConflict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.remoteSize = source["remoteSize"];
	        this.remoteModified = source["remoteModified"];
	    }
	}
	export class UploadPlan {
	    id: string;
	    total: number;
	    conflicts: UploadConflict[];
	    warning: string;
	
	    static createFrom(source: any = {}) {
	        return new UploadPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.total = source["total"];
	        this.conflicts = this.convertValues(source["conflicts"], UploadConflict);
	        this.warning = source["warning"];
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

export namespace profiles {
	
	export class Profile {
	    id: string;
	    name: string;
	    endpoint: string;
	    accessKey: string;
	    bucket: string;
	    region: string;
	
	    static createFrom(source: any = {}) {
	        return new Profile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.endpoint = source["endpoint"];
	        this.accessKey = source["accessKey"];
	        this.bucket = source["bucket"];
	        this.region = source["region"];
	    }
	}

}

export namespace s3 {
	
	export class Entry {
	    key: string;
	    name: string;
	    isFolder: boolean;
	    size: number;
	    lastModified: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.name = source["name"];
	        this.isFolder = source["isFolder"];
	        this.size = source["size"];
	        this.lastModified = source["lastModified"];
	    }
	}
	export class ListPage {
	    entries: Entry[];
	    nextToken: string;
	    hasMore: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ListPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entries = this.convertValues(source["entries"], Entry);
	        this.nextToken = source["nextToken"];
	        this.hasMore = source["hasMore"];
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
	export class PrefixStats {
	    count: number;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new PrefixStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.count = source["count"];
	        this.size = source["size"];
	    }
	}

}

export namespace transfers {
	
	export class View {
	    id: string;
	    kind: string;
	    name: string;
	    key: string;
	    size: number;
	    done: number;
	    status: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new View(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.key = source["key"];
	        this.size = source["size"];
	        this.done = source["done"];
	        this.status = source["status"];
	        this.error = source["error"];
	    }
	}

}

