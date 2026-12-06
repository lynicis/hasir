# Graph Report - proto  (2026-12-05)

## Corpus Check
- 35 files · ~49,102 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 10 file(s) not represented in the graph (top: .proto 6, (none) 3, .lock 1)

## Summary
- 1087 nodes · 2428 edges · 102 communities (30 shown, 72 thin omitted)
- Extraction: 93% EXTRACTED · 7% INFERRED · 0% AMBIGUOUS · INFERRED: 179 edges (avg confidence: 0.77)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `d6811693`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- connectrpc.com/connect.Request
- validate_pb.d.ts
- registry.pb.go
- Organization
- validate_pb.js
- Visibility
- Pagination
- registry_pb.js
- organization_pb.d.ts
- registry_pb.d.ts
- organization_pb.js
- Commit
- user_pb.d.ts
- @bufbuild/protobuf
- userServiceClient
- user_pb.js
- SDK
- UpdateMemberRoleRequest
- KeyResponse
- FileTreeNode
- GetMembersResponse
- UpdateSdkPreferencesRequest
- user-UserService_connectquery.js
- google.golang.org/protobuf/runtime/protoimpl.MessageState
- file_user_v1_user_proto_rawDescGZIP
- organization-OrganizationService_connectquery.js
- organizationServiceClient
- registry-RegistryService_connectquery.js
- SDK
- NodeType
- google.golang.org/protobuf/reflect/protoreflect.Message
- Repository
- buf.yaml
- buf.gen.yaml
- Hasir Proto
- GetFilePreviewResponse
- GetRepositoriesResponse
- RegisterRequest
- UpdateUserRequest
- managed
- google.golang.org/protobuf/runtime/protoimpl.UnknownFields
- InvitationMember
- CreateSshKeyRequest
- DeleteMemberRequest
- GetFileTreeRequest
- InviteMemberRequest
- ResetPasswordRequest
- RespondToInvitationRequest
- google.golang.org/protobuf/runtime/protoimpl.SizeCache
- CreateApiKeyResponse
- DeleteOrganizationRequest
- GetMembersRequest
- GetRepositoryRequest
- IsInvitationValidRequest
- RenewTokensRequest
- RenewTokensResponse
- RevokeKeyRequest
- file_organization_v1_organization_proto_rawDescGZIP
- file_registry_v1_registry_proto_rawDescGZIP
- Proto Package Instructions (`packages/proto`)
- scripts
- Usage
- NodeType
- Development
- API Services
- Code Quality
- createOrganization
- deleteMember
- deleteOrganization
- getMembers
- getOrganization
- getOrganizations
- inviteMember
- isInvitationValid
- respondToInvitation
- search
- updateMemberRole
- updateOrganization
- createRepository
- deleteRepository
- getCommits
- getFilePreview
- getFileTree
- getRecentCommit
- getRepositories
- getRepository
- updateRepository
- updateSdkPreferences
- createApiKey
- createSshKey
- deleteAccount
- forgotPassword
- getApiKeys
- getSshKeys
- login
- register
- renewTokens
- resetPassword
- revokeApiKey
- revokeSshKey
- updateUser
- hasir/proto

## God Nodes (most connected - your core abstractions)
1. `organizationServiceClient` - 31 edges
2. `userServiceClient` - 30 edges
3. `registryServiceClient` - 29 edges
4. `Repository` - 28 edges
5. `Pagination` - 28 edges
6. `Commit` - 22 edges
7. `file_registry_v1_registry_proto_rawDescGZIP()` - 22 edges
8. `KeyResponse` - 22 edges
9. `Organization` - 20 edges
10. `SearchResponse` - 20 edges

## Surprising Connections (you probably didn't know these)
- `Organization` --references--> `Visibility`  [EXTRACTED]
  gen/go/organization/v1/organization.pb.go → gen/go/shared/visibility.pb.go
- `InvitationMember` --references--> `Role`  [EXTRACTED]
  gen/go/organization/v1/organization.pb.go → gen/go/shared/role.pb.go
- `CreateOrganizationRequest` --references--> `Visibility`  [EXTRACTED]
  gen/go/organization/v1/organization.pb.go → gen/go/shared/visibility.pb.go
- `organizationServiceClient` --references--> `GetOrganizationsRequest`  [EXTRACTED]
  gen/go/organization/v1/organizationv1connect/organization.connect.go → gen/go/organization/v1/organization.pb.go
- `organizationServiceClient` --references--> `GetOrganizationsResponse`  [EXTRACTED]
  gen/go/organization/v1/organizationv1connect/organization.connect.go → gen/go/organization/v1/organization.pb.go

## Import Cycles
- None detected.

## Communities (102 total, 72 thin omitted)

### Community 0 - "connectrpc.com/connect.Request"
Cohesion: 0.06
Nodes (14): NewOrganizationServiceHandler(), NewRegistryServiceHandler(), NewUserServiceHandler(), OrganizationServiceClient, OrganizationServiceHandler, UnimplementedOrganizationServiceHandler, RegistryServiceClient, registryServiceClient (+6 more)

### Community 1 - "validate_pb.d.ts"
Cohesion: 0.04
Nodes (45): RFC-3986, RFC-4122, RFC-5322, RFC-6874, RFC-7230, AnyRules, BoolRules, BytesRules (+37 more)

### Community 2 - "registry.pb.go"
Cohesion: 0.12
Nodes (16): file_organization_v1_organization_proto_init(), init(), NewOrganizationServiceClient(), file_registry_v1_registry_proto_init(), init(), NewRegistryServiceClient(), file_shared_filter_proto_init(), init() (+8 more)

### Community 3 - "Organization"
Cohesion: 0.06
Nodes (5): GetOrganizationResponse, GetOrganizationsResponse, Organization, SearchRequest, SearchResponse

### Community 4 - "validate_pb.js"
Cohesion: 0.05
Nodes (40): AnyRulesSchema, BoolRulesSchema, BytesRulesSchema, DoubleRulesSchema, DurationRulesSchema, EnumRulesSchema, field, FieldMaskRulesSchema (+32 more)

### Community 5 - "Visibility"
Cohesion: 0.06
Nodes (5): file_shared_visibility_proto_rawDescGZIP(), Visibility, CreateRepositoryRequest, UpdateOrganizationRequest, UpdateRepositoryRequest

### Community 6 - "Pagination"
Cohesion: 0.07
Nodes (5): file_shared_filter_proto_rawDescGZIP(), Pagination, GetCommitsRequest, GetOrganizationsRequest, GetRepositoriesRequest

### Community 7 - "registry_pb.js"
Cohesion: 0.08
Nodes (24): Commit_UserSchema, CommitSchema, CreateRepositoryRequestSchema, DeleteRepositoryRequestSchema, FileTreeNodeSchema, GetCommitsRequestSchema, GetCommitsResponseSchema, GetFilePreviewRequestSchema (+16 more)

### Community 8 - "organization_pb.d.ts"
Cohesion: 0.08
Nodes (22): CreateOrganizationRequest, DeleteMemberRequest, DeleteOrganizationRequest, GetMembersRequest, GetMembersResponse, GetOrganizationRequest, GetOrganizationResponse, GetOrganizationsRequest (+14 more)

### Community 9 - "registry_pb.d.ts"
Cohesion: 0.08
Nodes (22): Commit, Commit_User, CreateRepositoryRequest, DeleteRepositoryRequest, FileTreeNode, GetCommitsRequest, GetCommitsResponse, GetFilePreviewRequest (+14 more)

### Community 10 - "organization_pb.js"
Cohesion: 0.09
Nodes (22): CreateOrganizationRequestSchema, DeleteMemberRequestSchema, DeleteOrganizationRequestSchema, file_organization_v1_organization, GetMembersRequestSchema, GetMembersResponseSchema, GetOrganizationRequestSchema, GetOrganizationResponseSchema (+14 more)

### Community 12 - "user_pb.d.ts"
Cohesion: 0.11
Nodes (17): file_buf_validate_validate, file_shared_filter, PaginationSchema, CreateApiKeyRequest, CreateApiKeyResponse, CreateSshKeyRequest, ForgotPasswordRequest, Key (+9 more)

### Community 13 - "@bufbuild/protobuf"
Cohesion: 0.11
Nodes (15): Pagination, Role, AUTHOR, OWNER, READER, UNSPECIFIED, Visibility, PRIVATE (+7 more)

### Community 14 - "userServiceClient"
Cohesion: 0.16
Nodes (3): userServiceClient, LoginRequest, TokenEnvelope

### Community 15 - "user_pb.js"
Cohesion: 0.12
Nodes (16): CreateApiKeyRequestSchema, CreateApiKeyResponseSchema, CreateSshKeyRequestSchema, file_user_v1_user, ForgotPasswordRequestSchema, KeyResponseSchema, KeySchema, LoginRequestSchema (+8 more)

### Community 16 - "SDK"
Cohesion: 0.12
Nodes (17): SDK, SDK_CSHARP_CONNECTRPC, SDK_CSHARP_GRPC, SDK_CSHARP_PROTOBUF, SDK_GO_CONNECTRPC, SDK_GO_GRPC, SDK_GO_PROTOBUF, SDK_JAVA_CONNECTRPC (+9 more)

### Community 22 - "user-UserService_connectquery.js"
Cohesion: 0.14
Nodes (13): createApiKey, createSshKey, deleteAccount, forgotPassword, getApiKeys, getSshKeys, login, register (+5 more)

### Community 25 - "organization-OrganizationService_connectquery.js"
Cohesion: 0.15
Nodes (12): createOrganization, deleteMember, deleteOrganization, getMembers, getOrganization, getOrganizations, inviteMember, isInvitationValid (+4 more)

### Community 27 - "registry-RegistryService_connectquery.js"
Cohesion: 0.18
Nodes (10): createRepository, deleteRepository, getCommits, getFilePreview, getFileTree, getRecentCommit, getRepositories, getRepository (+2 more)

### Community 32 - "buf.yaml"
Cohesion: 0.22
Nodes (8): breaking, use, deps, lint, use, modules, path, version

### Community 33 - "buf.gen.yaml"
Cohesion: 0.22
Nodes (7): clean, plugins, include_imports, local, opt, out, version

### Community 34 - "Hasir Proto"
Cohesion: 0.22
Nodes (9): Contributing, Features, Hasir Proto, Installation, License, Overview, Prerequisites, Project Structure (+1 more)

### Community 39 - "managed"
Cohesion: 0.25
Nodes (8): file_option, module, managed, disable, enabled, override, file_option, value

### Community 59 - "Proto Package Instructions (`packages/proto`)"
Cohesion: 0.40
Nodes (4): Code Map, Commands, Key Conventions, Proto Package Instructions (`packages/proto`)

### Community 60 - "scripts"
Cohesion: 0.40
Nodes (5): scripts, format, lint, proto, sec

### Community 61 - "Usage"
Cohesion: 0.40
Nodes (5): Breaking Change Detection, Formatting, Generating Code, Linting, Usage

### Community 62 - "NodeType"
Cohesion: 0.50
Nodes (4): NodeType, DIRECTORY, FILE, UNSPECIFIED

### Community 63 - "Development"
Cohesion: 0.50
Nodes (4): Adding New Services, Dependencies, Development, Versioning

### Community 64 - "API Services"
Cohesion: 0.50
Nodes (4): API Services, OrganizationService, RegistryService, UserService

### Community 65 - "Code Quality"
Cohesion: 0.50
Nodes (4): Breaking Change Detection, Code Quality, Linting Rules, Pre-commit Hooks

## Knowledge Gaps
- **73 isolated node(s):** `UNSPECIFIED`, `IF_ZERO_VALUE`, `ALWAYS`, `UNSPECIFIED`, `HTTP_HEADER_NAME` (+68 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 596 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **72 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `@bufbuild/protobuf` connect `@bufbuild/protobuf` to `validate_pb.d.ts`, `validate_pb.js`, `registry_pb.js`, `organization_pb.d.ts`, `registry_pb.d.ts`, `organization_pb.js`, `user_pb.d.ts`, `user_pb.js`?**
  _High betweenness centrality (0.036) - this node is a cross-community bridge._
- **What connects `UNSPECIFIED`, `IF_ZERO_VALUE`, `ALWAYS` to the rest of the system?**
  _73 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `connectrpc.com/connect.Request` be split into smaller, more focused modules?**
  _Cohesion score 0.06372549019607843 - nodes in this community are weakly interconnected._
- **Why does `UpdateRepositoryRequest` connect `Visibility` to `connectrpc.com/connect.Request`, `registry.pb.go`, `google.golang.org/protobuf/runtime/protoimpl.UnknownFields`, `google.golang.org/protobuf/runtime/protoimpl.SizeCache`, `google.golang.org/protobuf/runtime/protoimpl.MessageState`?**
  _High betweenness centrality (0.027) - this node is a cross-community bridge._
- **Should `validate_pb.d.ts` be split into smaller, more focused modules?**
  _Cohesion score 0.043478260869565216 - nodes in this community are weakly interconnected._
- **Why does `CreateRepositoryRequest` connect `Visibility` to `connectrpc.com/connect.Request`, `registry.pb.go`, `google.golang.org/protobuf/runtime/protoimpl.UnknownFields`, `google.golang.org/protobuf/runtime/protoimpl.SizeCache`, `google.golang.org/protobuf/runtime/protoimpl.MessageState`?**
  _High betweenness centrality (0.020) - this node is a cross-community bridge._
- **Should `registry.pb.go` be split into smaller, more focused modules?**
  _Cohesion score 0.12121212121212122 - nodes in this community are weakly interconnected._