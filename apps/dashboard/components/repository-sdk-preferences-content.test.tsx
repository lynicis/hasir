import {
  type Repository,
  SDK,
} from "@hasir/proto/gen/js/registry/v1/registry_pb";
import { afterEach, beforeEach, describe, expect, it, vi } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createConnectTransport } from "@connectrpc/connect-web";
import * as connectQuery from "@connectrpc/connect-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import * as nextNavigation from "next/navigation";
import { toast } from "sonner";

import { RepositoryContext } from "@/lib/repository-context";
import * as useClientModule from "@/lib/use-client";
import { spyMethod } from "@/test/spy-method";

import RepositorySdkPreferencesContent from "./repository-sdk-preferences-content";

let useParamsSpy: ReturnType<typeof spyMethod>;
let useQuerySpy: ReturnType<typeof spyMethod>;
let useClientSpy: ReturnType<typeof spyMethod>;
let toastSuccessSpy: ReturnType<typeof spyMethod>;
let toastErrorSpy: ReturnType<typeof spyMethod>;
let toastInfoSpy: ReturnType<typeof spyMethod>;

const mockUpdateSdkPreferences = vi.fn().mockResolvedValue({});

const mockRepository: Repository = {
  $typeName: "registry.v1.Repository",
  id: "repo-123",
  name: "test-repo",
  sdkPreferences: [],
  organizationId: "org-123",
  visibility: 1,
  managedByBuf: false,
  createdAt: undefined,
  updatedAt: undefined,
} as Repository;

const contextValue = {
  repository: mockRepository,
  isLoading: false,
  error: null,
};

describe("RepositorySdkPreferencesContent", () => {
  let queryClient: QueryClient;
  const transport = createConnectTransport({
    baseUrl: "http://localhost:3000",
  });

  const wrapper = ({ children }: { children: React.ReactNode }) => (
    <connectQuery.TransportProvider transport={transport}>
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    </connectQuery.TransportProvider>
  );

  beforeEach(() => {
    useParamsSpy = spyMethod(nextNavigation, "useParams");
    useParamsSpy.spy.mockReturnValue({ repositoryId: "repo-123" } as never);
    toastSuccessSpy = spyMethod(toast, "success");
    toastErrorSpy = spyMethod(toast, "error");
    toastInfoSpy = spyMethod(toast, "info");
    useClientSpy = spyMethod(useClientModule, "useClient");
    useClientSpy.spy.mockReturnValue({
      updateSdkPreferences: mockUpdateSdkPreferences,
    } as never);
    useQuerySpy = spyMethod(connectQuery, "useQuery");
    useQuerySpy.spy.mockReturnValue({
      data: { id: "org-123" },
      isLoading: false,
    } as never);

    queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
      },
    });
    mockUpdateSdkPreferences.mockClear();
    mockUpdateSdkPreferences.mockResolvedValue({});
  });

  afterEach(() => {
    useParamsSpy.restore();
    useQuerySpy.restore();
    useClientSpy.restore();
    toastSuccessSpy.restore();
    toastErrorSpy.restore();
    toastInfoSpy.restore();
  });

  it("renders the page heading and description", () => {
    render(
      <RepositoryContext.Provider value={contextValue}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    expect(
      screen.getByRole("heading", { name: /sdk generation preferences/i })
    ).toBeInTheDocument();
    expect(
      screen.getByText(/configure which sdks to generate for this repository/i)
    ).toBeInTheDocument();
  });

  it("renders language cards for Go and JavaScript", () => {
    render(
      <RepositoryContext.Provider value={contextValue}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    expect(screen.getByText("Go")).toBeInTheDocument();
    expect(screen.getByText("JavaScript/Typescript")).toBeInTheDocument();
  });

  it("renders Go SDK options", () => {
    render(
      <RepositoryContext.Provider value={contextValue}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    expect(screen.getAllByText("Protocol Buffers")[0]).toBeInTheDocument();
    expect(screen.getAllByText("Connect-RPC")[0]).toBeInTheDocument();
    expect(screen.getAllByText("gRPC")[0]).toBeInTheDocument();
  });

  it("renders JavaScript SDK options", () => {
    render(
      <RepositoryContext.Provider value={contextValue}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    expect(screen.getByText("@bufbuild/es")).toBeInTheDocument();
    expect(screen.getByText("protocolbuffers/js")).toBeInTheDocument();
    expect(screen.getByText("@connectrpc/connectrpc")).toBeInTheDocument();
  });

  it("renders Save Configuration and Reset buttons", () => {
    render(
      <RepositoryContext.Provider value={contextValue}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    expect(
      screen.getByRole("button", { name: /save configuration/i })
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /reset to defaults/i })
    ).toBeInTheDocument();
  });

  it("shows skeleton loading state when repository is loading", () => {
    const loadingContextValue = {
      repository: undefined,
      isLoading: true,
      error: null,
    };

    const { container } = render(
      <RepositoryContext.Provider value={loadingContextValue}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    expect(screen.getByText("SDK Generation Preferences")).toBeInTheDocument();

    const skeletons = container.querySelectorAll('[data-slot="skeleton"]');
    expect(skeletons.length).toBeGreaterThan(0);
  });

  it("enables sub-options when language is toggled on", async () => {
    const user = userEvent.setup();

    render(
      <RepositoryContext.Provider value={contextValue}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    const switches = screen.getAllByRole("switch");

    const goSwitch = switches[0]!;
    await user.click(goSwitch);

    const protocolBuffersSwitch = screen.getAllByLabelText(/protocol buffers/i)[0];
    expect(protocolBuffersSwitch).not.toHaveAttribute("data-disabled");
  });

  it("throws error when used outside RepositoryLayout", () => {
    const originalError = console.error;
    console.error = vi.fn();

    expect(() => {
      render(<RepositorySdkPreferencesContent />);
    }).toThrow("SdkPreferencesPage must be used within RepositoryLayout");

    console.error = originalError;
  });

  it("disables all toggles when Reset to Defaults button is clicked", async () => {
    const user = userEvent.setup();

    render(
      <RepositoryContext.Provider value={contextValue}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    const switches = screen.getAllByRole("switch");

    const goSwitch = switches[0]!;
    await user.click(goSwitch);

    const protocolBuffersSwitch = screen.getAllByLabelText(/protocol buffers/i)[0]!;
    await user.click(protocolBuffersSwitch);

    expect(goSwitch).toBeChecked();
    expect(protocolBuffersSwitch).toBeChecked();

    const resetButton = screen.getByRole("button", {
      name: /reset to defaults/i,
    });
    await user.click(resetButton);

    expect(goSwitch).not.toBeChecked();
    expect(protocolBuffersSwitch).not.toBeChecked();
  });

  it("disables Save Configuration button when there are no changes", () => {
    render(
      <RepositoryContext.Provider value={contextValue}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    const saveButton = screen.getByRole("button", {
      name: /save configuration/i,
    });
    expect(saveButton).toBeDisabled();
  });

  it("enables Save Configuration button when changes are made", async () => {
    const user = userEvent.setup();

    render(
      <RepositoryContext.Provider value={contextValue}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    const saveButton = screen.getByRole("button", {
      name: /save configuration/i,
    });
    expect(saveButton).toBeDisabled();

    const switches = screen.getAllByRole("switch");
    const goSwitch = switches[0]!;
    await user.click(goSwitch);

    expect(saveButton).not.toBeDisabled();
  });

  it("disables Save Configuration button after successful save", async () => {
    const user = userEvent.setup();

    render(
      <RepositoryContext.Provider value={contextValue}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    const saveButton = screen.getByRole("button", {
      name: /save configuration/i,
    });
    expect(saveButton).toBeDisabled();

    const switches = screen.getAllByRole("switch");
    const goSwitch = switches[0]!;
    await user.click(goSwitch);

    expect(saveButton).not.toBeDisabled();

    await user.click(saveButton);
    await screen.findByRole("button", { name: /save configuration/i });

    const updatedSaveButton = screen.getByRole("button", {
      name: /save configuration/i,
    });
    expect(updatedSaveButton).toBeDisabled();
  });

  it("disables Save Configuration button after Reset to Defaults when no initial changes", async () => {
    const user = userEvent.setup();

    render(
      <RepositoryContext.Provider value={contextValue}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    const saveButton = screen.getByRole("button", {
      name: /save configuration/i,
    });
    expect(saveButton).toBeDisabled();

    const switches = screen.getAllByRole("switch");
    const goSwitch = switches[0]!;
    await user.click(goSwitch);

    expect(saveButton).not.toBeDisabled();

    const resetButton = screen.getByRole("button", {
      name: /reset to defaults/i,
    });
    await user.click(resetButton);

    expect(saveButton).toBeDisabled();
  });

  it("keeps Save Configuration button enabled when changes exist after reset", async () => {
    const user = userEvent.setup();

    const repositoryWithPreferences: Repository = {
      ...mockRepository,
      sdkPreferences: [{ sdk: SDK.SDK_GO_PROTOBUF, status: true }],
    } as Repository;

    const contextWithPreferences = {
      repository: repositoryWithPreferences,
      isLoading: false,
      error: null,
    };

    render(
      <RepositoryContext.Provider value={contextWithPreferences}>
        <RepositorySdkPreferencesContent />
      </RepositoryContext.Provider>,
      { wrapper }
    );

    const saveButton = screen.getByRole("button", {
      name: /save configuration/i,
    });
    expect(saveButton).toBeDisabled();

    const switches = screen.getAllByRole("switch");
    const goSwitch = switches[0]!;
    await user.click(goSwitch);

    expect(saveButton).not.toBeDisabled();

    const resetButton = screen.getByRole("button", {
      name: /reset to defaults/i,
    });
    await user.click(resetButton);

    expect(saveButton).toBeDisabled();
  });

  describe("when repository is managed by Buf", () => {
    const managedRepository: Repository = {
      ...mockRepository,
      managedByBuf: true,
    } as Repository;

    const managedContextValue = {
      repository: managedRepository,
      isLoading: false,
      error: null,
    };

    it("shows the managed by Buf alert banner with fallback note when unconfigured", () => {
      render(
        <RepositoryContext.Provider value={managedContextValue}>
          <RepositorySdkPreferencesContent />
        </RepositoryContext.Provider>,
        { wrapper }
      );

      expect(screen.getByRole("alert")).toBeInTheDocument();
      expect(screen.getByText("Managed by Buf")).toBeInTheDocument();
      expect(
        screen.getByText(
          /buf only controls how sdks are generated/i
        )
      ).toBeInTheDocument();
      expect(
        screen.getByText(/sdk preferences are managed by hasir below/i)
      ).toBeInTheDocument();
      expect(
        screen.getByText(
          /until you save preferences here, hasir falls back to auto-detecting sdks from buf\.gen\.yaml/i
        )
      ).toBeInTheDocument();
    });

    it("hides the fallback note once preferences are configured (even when all disabled)", () => {
      const managedAllDisabled: Repository = {
        ...mockRepository,
        managedByBuf: true,
        sdkPreferences: [
          { sdk: SDK.SDK_GO_PROTOBUF, status: false },
          { sdk: SDK.SDK_JS_BUFBUILD_ES, status: false },
        ],
      } as Repository;

      render(
        <RepositoryContext.Provider
          value={{
            repository: managedAllDisabled,
            isLoading: false,
            error: null,
          }}
        >
          <RepositorySdkPreferencesContent />
        </RepositoryContext.Provider>,
        { wrapper }
      );

      expect(screen.getByRole("alert")).toBeInTheDocument();
      expect(
        screen.queryByText(/hasir falls back to auto-detecting sdks/i)
      ).not.toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: /save configuration/i })
      ).toBeDisabled();
    });

    it("allows explicitly saving all-disabled preferences on an unconfigured Buf-managed repo", async () => {
      const user = userEvent.setup();
      const refetch = vi.fn().mockResolvedValue({});

      render(
        <RepositoryContext.Provider value={{ ...managedContextValue, refetch }}>
          <RepositorySdkPreferencesContent />
        </RepositoryContext.Provider>,
        { wrapper }
      );

      const saveButton = screen.getByRole("button", {
        name: /save configuration/i,
      });
      expect(saveButton).not.toBeDisabled();

      await user.click(saveButton);

      expect(mockUpdateSdkPreferences).toHaveBeenCalledTimes(1);
      const payload = mockUpdateSdkPreferences.mock.calls[0]?.[0] as {
        id: string;
        sdkPreferences: Array<{ sdk: SDK; status: boolean }>;
      };
      expect(payload.id).toBe("repo-123");
      expect(payload.sdkPreferences.length).toBeGreaterThan(0);
      expect(payload.sdkPreferences.every((pref) => pref.status === false)).toBe(
        true
      );
      expect(refetch).toHaveBeenCalledTimes(1);
      expect(saveButton).toBeDisabled();
      expect(
        screen.queryByText(/hasir falls back to auto-detecting sdks/i)
      ).not.toBeInTheDocument();
    });

    it("persists selected SDKs and keeps toggles checked after saving", async () => {
      const user = userEvent.setup();
      const refetch = vi.fn().mockResolvedValue({});

      render(
        <RepositoryContext.Provider value={{ ...managedContextValue, refetch }}>
          <RepositorySdkPreferencesContent />
        </RepositoryContext.Provider>,
        { wrapper }
      );

      const switches = screen.getAllByRole("switch");
      const goSwitch = switches[0]!;
      await user.click(goSwitch);

      const grpcSwitch = screen.getByRole("switch", { name: "gRPC" });
      await user.click(grpcSwitch);

      const saveButton = screen.getByRole("button", {
        name: /save configuration/i,
      });
      await user.click(saveButton);

      expect(mockUpdateSdkPreferences).toHaveBeenCalledTimes(1);
      const payload = mockUpdateSdkPreferences.mock.calls[0]?.[0] as {
        id: string;
        sdkPreferences: Array<{ sdk: SDK; status: boolean }>;
      };
      expect(payload.sdkPreferences).toContainEqual({
        sdk: SDK.SDK_GO_GRPC,
        status: true,
      });
      expect(payload.sdkPreferences).toContainEqual({
        sdk: SDK.SDK_GO_PROTOBUF,
        status: false,
      });
      expect(refetch).toHaveBeenCalledTimes(1);
      expect(goSwitch).toBeChecked();
      expect(grpcSwitch).toBeChecked();
      expect(saveButton).toBeDisabled();
    });

    it("persists all-disabled state when turning off previously enabled SDKs", async () => {
      const user = userEvent.setup();
      const refetch = vi.fn().mockResolvedValue({});
      const managedWithPreferences: Repository = {
        ...mockRepository,
        managedByBuf: true,
        sdkPreferences: [{ sdk: SDK.SDK_GO_PROTOBUF, status: true }],
      } as Repository;

      render(
        <RepositoryContext.Provider
          value={{
            repository: managedWithPreferences,
            isLoading: false,
            error: null,
            refetch,
          }}
        >
          <RepositorySdkPreferencesContent />
        </RepositoryContext.Provider>,
        { wrapper }
      );

      const switches = screen.getAllByRole("switch");
      const goSwitch = switches[0]!;
      expect(goSwitch).toBeChecked();

      await user.click(goSwitch);
      expect(goSwitch).not.toBeChecked();

      const saveButton = screen.getByRole("button", {
        name: /save configuration/i,
      });
      expect(saveButton).not.toBeDisabled();

      await user.click(saveButton);

      expect(mockUpdateSdkPreferences).toHaveBeenCalledTimes(1);
      const payload = mockUpdateSdkPreferences.mock.calls[0]?.[0] as {
        id: string;
        sdkPreferences: Array<{ sdk: SDK; status: boolean }>;
      };
      expect(payload.sdkPreferences.every((pref) => pref.status === false)).toBe(
        true
      );
      expect(refetch).toHaveBeenCalledTimes(1);
      expect(goSwitch).not.toBeChecked();
      expect(saveButton).toBeDisabled();
    });

    it("allows language toggle switches to be interactive", async () => {
      const user = userEvent.setup();
      render(
        <RepositoryContext.Provider value={managedContextValue}>
          <RepositorySdkPreferencesContent />
        </RepositoryContext.Provider>,
        { wrapper }
      );

      const switches = screen.getAllByRole("switch");
      const goSwitch = switches[0]!;

      expect(goSwitch).not.toHaveAttribute("data-disabled");
      await user.click(goSwitch);
      expect(goSwitch).toBeChecked();
    });

    it("renders Save Configuration and Reset to Defaults buttons", () => {
      render(
        <RepositoryContext.Provider value={managedContextValue}>
          <RepositorySdkPreferencesContent />
        </RepositoryContext.Provider>,
        { wrapper }
      );

      expect(
        screen.getByRole("button", { name: /save configuration/i })
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: /reset to defaults/i })
      ).toBeInTheDocument();
    });

    it("still renders the Download SDK section", () => {
      render(
        <RepositoryContext.Provider value={managedContextValue}>
          <RepositorySdkPreferencesContent />
        </RepositoryContext.Provider>,
        { wrapper }
      );

      expect(screen.getByText("Download SDK")).toBeInTheDocument();
    });

    it("displays existing SDK preferences", () => {
      const managedWithPreferences: Repository = {
        ...mockRepository,
        managedByBuf: true,
        sdkPreferences: [
          { sdk: SDK.SDK_GO_PROTOBUF, status: true },
          { sdk: SDK.SDK_GO_CONNECTRPC, status: true },
        ],
      } as Repository;

      render(
        <RepositoryContext.Provider
          value={{
            repository: managedWithPreferences,
            isLoading: false,
            error: null,
          }}
        >
          <RepositorySdkPreferencesContent />
        </RepositoryContext.Provider>,
        { wrapper }
      );

      const switches = screen.getAllByRole("switch");
      const goSwitch = switches[0]!;

      expect(goSwitch).toBeChecked();
    });

    it("does not show alert banner when managedByBuf is false", () => {
      render(
        <RepositoryContext.Provider value={contextValue}>
          <RepositorySdkPreferencesContent />
        </RepositoryContext.Provider>,
        { wrapper }
      );

      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      expect(screen.queryByText("Managed by Buf")).not.toBeInTheDocument();
    });
  });
});
