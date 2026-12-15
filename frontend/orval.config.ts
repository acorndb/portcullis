import { defineConfig } from "orval";

// v1 frontend client generated from the IDL-derived API document
// (idl/api/portcullis-v1.yaml, written by backend/cmd/codegen from
// idl/thrift/*.thrift). The document is client-generation input only — the
// canonical, hand-maintained OpenAPI spec remains the v4 document, and a real
// OpenAPI output for v1 is future work. Server models/routes come from the same
// IDL through hz, so one generation keeps both ends in sync.
//
// v4 client generation is retired: the remaining v4 pages are migrated to v1
// one by one, and src/api/generated/client is frozen until its last consumer is
// gone. This config therefore has no v4 project.
export default defineConfig({
  apiV1: {
    input: { target: "../idl/api/portcullis-v1.yaml" },
    output: {
      mode: "tags-split",
      target: "src/api/generated/client-v1",
      schemas: "src/api/generated/client-v1/schemas",
      client: "fetch",
      clean: true,
      mock: false,
      override: {
        mutator: { path: "src/shared/api/mutator.ts", name: "customInstance" },
      },
    },
  },
});
