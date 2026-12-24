import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  type mock,
  vi,
} from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { createConnectTransport } from "@connectrpc/connect-web";
import * as connectQuery from "@connectrpc/connect-query";
import userEvent from "@testing-library/user-event";
import { toast } from "sonner";

import * as useClientModule from "@/lib/use-client";
import { spyMethod } from "@/test/spy-method";

import { SshApiKeyPanel } from "./ssh-api-key-panel";

type MockKey = {
  id: string;
  name: string;
};

let toastSuccessSpy: ReturnType<typeof spyMethod>;
let toastErrorSpy: ReturnType<typeof spyMethod>;
let toastSuccess: ReturnType<typeof spyMethod>["spy"];
let toastError: ReturnType<typeof spyMethod>["spy"];
let useQuerySpy: ReturnType<typeof spyMethod>;
let useClientSpy: ReturnType<typeof spyMethod>;

const mockSshKeys = {
  data: { keys: [] as MockKey[], totalPage: 1 },
  isLoading: false,
  refetch: vi.fn(),
};

const mockApiKeys = {
  data: { keys: [] as MockKey[], totalPage: 1 },
  isLoading: false,
  refetch: vi.fn(),
};

const mockUserClient = {
  createSshKey: vi.fn(),
  revokeSshKey: vi.fn(),
  createApiKey: vi.fn(),
  revokeApiKey: vi.fn(),
};

describe("SshApiKeyPanel", () => {
  let clipboardWriteTextSpy: ReturnType<typeof mock>;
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
    toastSuccessSpy = spyMethod(toast, "success");
    toastErrorSpy = spyMethod(toast, "error");
    toastSuccess = toastSuccessSpy.spy;
    toastError = toastErrorSpy.spy;
    toastSuccess.mockImplementation(() => "" as never);
    toastError.mockImplementation(() => "" as never);

    useClientSpy = spyMethod(useClientModule, "useClient");
    useClientSpy.spy.mockReturnValue(mockUserClient as never);

    useQuerySpy = spyMethod(connectQuery, "useQuery");
    useQuerySpy.spy.mockImplementation(((
      queryFn: (...args: unknown[]) => unknown
    ) => {
      if (
        queryFn.name === "getSshKeys" ||
        queryFn.toString().includes("SshKey")
      ) {
        return mockSshKeys;
      }
      if (
        queryFn.name === "getApiKeys" ||
        queryFn.toString().includes("ApiKey")
      ) {
        return mockApiKeys;
      }
      return mockSshKeys;
    }) as never);

    queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
      },
    });

    mockSshKeys.data = { keys: [] as MockKey[], totalPage: 1 };
    mockSshKeys.isLoading = false;
    mockSshKeys.refetch = vi.fn();

    mockApiKeys.data = { keys: [] as MockKey[], totalPage: 1 };
    mockApiKeys.isLoading = false;
    mockApiKeys.refetch = vi.fn();

    mockUserClient.createSshKey.mockReset();
    mockUserClient.revokeSshKey.mockReset();
    mockUserClient.createApiKey.mockReset();
    mockUserClient.revokeApiKey.mockReset();

    clipboardWriteTextSpy = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      value: {
        writeText: clipboardWriteTextSpy,
      },
      writable: true,
      configurable: true,
    });
  });

  afterEach(() => {
    useQuerySpy.restore();
    useClientSpy.restore();
    toastSuccessSpy.restore();
    toastErrorSpy.restore();
  });

  describe("Initial Rendering", () => {
    it("renders SSH and API sections with proper headings", () => {
      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByText(/ssh & api access/i)).toBeInTheDocument();
      expect(
        screen.getByRole("heading", { name: /ssh public keys/i })
      ).toBeInTheDocument();
      expect(
        screen.getByRole("heading", { name: /^api keys$/i, level: 3 })
      ).toBeInTheDocument();
    });

    it("shows empty state for SSH keys", () => {
      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByText(/no ssh keys yet/i)).toBeInTheDocument();
      expect(
        screen.getByText(
          /add your first ssh public key to enable secure authentication/i
        )
      ).toBeInTheDocument();
    });

    it("shows empty state for API keys", () => {
      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByText(/no api keys yet/i)).toBeInTheDocument();
      expect(
        screen.getByText(
          /generate your first api key to get started with programmatic access/i
        )
      ).toBeInTheDocument();
    });

    it("renders SSH key form with public key input", () => {
      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByLabelText(/^public key$/i)).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: /add ssh key/i })
      ).toBeInTheDocument();
    });

    it("disables add button when SSH key input is empty", () => {
      render(<SshApiKeyPanel />, { wrapper });

      const addButton = screen.getByRole("button", { name: /add ssh key/i });
      expect(addButton).toBeDisabled();
    });

    it("shows loading state for SSH keys", () => {
      mockSshKeys.isLoading = true;
      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByText(/loading ssh keys/i)).toBeInTheDocument();
    });

    it("shows loading state for API keys", () => {
      mockApiKeys.isLoading = true;
      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByText(/loading api keys/i)).toBeInTheDocument();
    });
  });

  describe("SSH Key Management", () => {
    it("adds a new SSH key", async () => {
      const user = userEvent.setup({ delay: null });

      mockUserClient.createSshKey.mockResolvedValueOnce({});
      mockSshKeys.refetch.mockResolvedValueOnce({
        data: {
          keys: [{ id: "ssh-1", name: "SSH Key 1" }],
        },
      });

      render(<SshApiKeyPanel />, { wrapper });

      const nameInput = screen.getByLabelText(/^key name$/i, {
        selector: "#ssh-key-name",
      });
      const keyInput = screen.getByLabelText(/^public key$/i);
      const addButton = screen.getByRole("button", { name: /add ssh key/i });

      await user.type(nameInput, "SSH Key 1");
      await user.type(
        keyInput,
        "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGq user@example.com"
      );

      await waitFor(() => {
        expect(addButton).toBeEnabled();
      });

      await user.click(addButton);

      await waitFor(() => {
        expect(mockUserClient.createSshKey).toHaveBeenCalledWith({
          name: "SSH Key 1",
          publicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGq user@example.com",
        });
      });

      await waitFor(() => {
        expect(mockSshKeys.refetch).toHaveBeenCalled();
      });

      await waitFor(() => {
        expect(toastSuccess).toHaveBeenCalledWith(
          "SSH key added successfully",
          expect.any(Object)
        );
      });
    });

    it("displays SSH keys from query", () => {
      mockSshKeys.data = {
        keys: [
          { id: "ssh-1", name: "Work Laptop" },
          { id: "ssh-2", name: "Home Desktop" },
        ],
        totalPage: 1,
      };

      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByText("Work Laptop")).toBeInTheDocument();
      expect(screen.getByText("Home Desktop")).toBeInTheDocument();
      expect(screen.getByText(/key id: ssh-1/i)).toBeInTheDocument();
      expect(screen.getByText(/key id: ssh-2/i)).toBeInTheDocument();
    });

    it("deletes SSH key", async () => {
      const user = userEvent.setup({ delay: null });

      mockSshKeys.data = {
        keys: [{ id: "ssh-1", name: "Work Laptop" }],
        totalPage: 1,
      };

      mockUserClient.revokeSshKey.mockResolvedValueOnce({});
      mockSshKeys.refetch.mockResolvedValueOnce({
        data: { keys: [], totalPage: 1 },
      });

      render(<SshApiKeyPanel />, { wrapper });

      const deleteButton = screen.getByRole("button", {
        name: /delete ssh key/i,
      });

      await user.click(deleteButton);

      await waitFor(() => {
        expect(mockUserClient.revokeSshKey).toHaveBeenCalledWith({
          id: "ssh-1",
        });
      });

      await waitFor(() => {
        expect(mockSshKeys.refetch).toHaveBeenCalled();
      });

      await waitFor(() => {
        expect(toastSuccess).toHaveBeenCalledWith(
          "SSH key deleted",
          expect.any(Object)
        );
      });
    });

    it("clears form after adding SSH key", async () => {
      const user = userEvent.setup({ delay: null });

      mockUserClient.createSshKey.mockResolvedValueOnce({});
      mockSshKeys.refetch.mockResolvedValueOnce({
        data: { keys: [], totalPage: 1 },
      });

      render(<SshApiKeyPanel />, { wrapper });

      const nameInput = screen.getByLabelText(/^key name$/i, {
        selector: "#ssh-key-name",
      });
      const keyInput = screen.getByLabelText(/^public key$/i);

      await user.type(nameInput, "Test Key");
      await user.type(keyInput, "ssh-ed25519 AAAAC3 user@example.com");

      await waitFor(() => {
        expect(
          screen.getByRole("button", { name: /add ssh key/i })
        ).toBeEnabled();
      });

      await user.click(screen.getByRole("button", { name: /add ssh key/i }));

      await waitFor(() => {
        expect(nameInput).toHaveValue("");
        expect(keyInput).toHaveValue("");
      });
    });
  });

  describe("API Key Management", () => {
    it("generates a new API key", async () => {
      const user = userEvent.setup({ delay: null });

      mockUserClient.createApiKey.mockResolvedValueOnce({
        key: "api_key_12345678",
      });

      mockApiKeys.refetch.mockResolvedValueOnce({
        data: {
          keys: [{ id: "api-1", name: "API Key 1" }],
        },
      });

      render(<SshApiKeyPanel />, { wrapper });

      const nameInput = screen.getByLabelText(/key name/i, {
        selector: "#api-key-name",
      });
      const generateButton = screen.getByRole("button", {
        name: /generate key/i,
      });

      await user.type(nameInput, "Production API");
      await user.click(generateButton);

      await waitFor(() => {
        expect(mockUserClient.createApiKey).toHaveBeenCalledWith({
          name: "Production API",
        });
      });

      await waitFor(() => {
        expect(mockApiKeys.refetch).toHaveBeenCalled();
      });
    });

    it("displays API keys from query", () => {
      mockApiKeys.data = {
        keys: [
          { id: "api-1", name: "Production API" },
          { id: "api-2", name: "Development Key" },
        ],
        totalPage: 1,
      };

      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByText("Production API")).toBeInTheDocument();
      expect(screen.getByText("Development Key")).toBeInTheDocument();
    });

    it("deletes API key", async () => {
      const user = userEvent.setup({ delay: null });

      mockApiKeys.data = {
        keys: [{ id: "api-1", name: "Production API" }],
        totalPage: 1,
      };

      mockUserClient.revokeApiKey.mockResolvedValueOnce({});
      mockApiKeys.refetch.mockResolvedValueOnce({
        data: { keys: [], totalPage: 1 },
      });

      render(<SshApiKeyPanel />, { wrapper });

      const deleteButton = screen.getByRole("button", {
        name: /delete api key/i,
      });

      await user.click(deleteButton);

      await waitFor(() => {
        expect(mockUserClient.revokeApiKey).toHaveBeenCalledWith({
          id: "api-1",
        });
      });

      await waitFor(() => {
        expect(mockApiKeys.refetch).toHaveBeenCalled();
      });

      await waitFor(() => {
        expect(toastSuccess).toHaveBeenCalledWith(
          "API key deleted",
          expect.any(Object)
        );
      });
    });

    it("shows full key for newly created API keys with copy button", async () => {
      const user = userEvent.setup({ delay: null });

      mockUserClient.createApiKey.mockResolvedValueOnce({
        key: "full-api-key-token-123",
      });

      mockApiKeys.refetch.mockImplementationOnce(async () => {
        mockApiKeys.data = {
          keys: [{ id: "api-1", name: "Production API" }],
          totalPage: 1,
        };
        return {
          data: mockApiKeys.data,
        };
      });

      render(<SshApiKeyPanel />, { wrapper });

      const keyNameInput = screen.getByLabelText(/^key name$/i, {
        selector: "#api-key-name",
      });
      const generateButton = screen.getByRole("button", {
        name: /generate key/i,
      });

      await user.type(keyNameInput, "Production API");
      await user.click(generateButton);

      await waitFor(() => {
        expect(screen.getByText("Production API")).toBeInTheDocument();
        expect(screen.getByText("full-api-key-token-123")).toBeInTheDocument();
      });

      const copyButton = await screen.findByRole("button", {
        name: /copy api key/i,
      });
      expect(copyButton).toBeInTheDocument();

      expect(screen.getByText("New")).toBeInTheDocument();
    });

    it("hides API key after it is no longer newly created", async () => {
      mockApiKeys.data = {
        keys: [{ id: "api-1", name: "Production API" }],
        totalPage: 1,
      };

      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByText("Production API")).toBeInTheDocument();

      expect(
        screen.getByText("Key is hidden for security")
      ).toBeInTheDocument();

      expect(
        screen.queryByRole("button", { name: /copy api key/i })
      ).not.toBeInTheDocument();
    });

    it("preserves and allows copying the created API key when refresh fails", async () => {
      const user = userEvent.setup({ delay: null });
      const writeTextSpy = vi.spyOn(navigator.clipboard, "writeText");

      mockUserClient.createApiKey.mockResolvedValueOnce({
        key: "ephemeral-secret-key-999",
      });
      mockApiKeys.refetch.mockRejectedValueOnce(new Error("network error"));

      render(<SshApiKeyPanel />, { wrapper });

      const keyNameInput = screen.getByLabelText(/^key name$/i, {
        selector: "#api-key-name",
      });
      const generateButton = screen.getByRole("button", {
        name: /generate key/i,
      });

      await user.type(keyNameInput, "Fallback Key");
      await user.click(generateButton);

      await waitFor(() => {
        expect(
          screen.getByText("ephemeral-secret-key-999")
        ).toBeInTheDocument();
      });

      await waitFor(() => {
        expect(toastError).toHaveBeenCalledWith(
          "API key created, but failed to refresh the list.",
          expect.any(Object)
        );
      });

      const copyButton = screen.getByRole("button", { name: /copy api key/i });
      await user.click(copyButton);

      await waitFor(() => {
        expect(writeTextSpy).toHaveBeenCalledWith("ephemeral-secret-key-999");
      });
      expect(toastSuccess).toHaveBeenCalledWith(
        "Copied to clipboard",
        expect.any(Object)
      );
    });

    it("preserves the created API key when refreshed list has no matching row", async () => {
      const user = userEvent.setup({ delay: null });

      mockUserClient.createApiKey.mockResolvedValueOnce({
        key: "unmatched-secret-key-777",
      });
      mockApiKeys.refetch.mockResolvedValueOnce({
        data: {
          keys: [{ id: "other-id", name: "Different Key" }],
          totalPage: 1,
        },
      });

      render(<SshApiKeyPanel />, { wrapper });

      const keyNameInput = screen.getByLabelText(/^key name$/i, {
        selector: "#api-key-name",
      });
      const generateButton = screen.getByRole("button", {
        name: /generate key/i,
      });

      await user.type(keyNameInput, "Off Page Key");
      await user.click(generateButton);

      await waitFor(() => {
        expect(
          screen.getByText("unmatched-secret-key-777")
        ).toBeInTheDocument();
      });
      expect(
        screen.getByRole("button", { name: /copy api key/i })
      ).toBeInTheDocument();
    });
  });

  describe("Form Validation", () => {
    it("enables add button only when SSH key input has content", async () => {
      const user = userEvent.setup({ delay: null });

      render(<SshApiKeyPanel />, { wrapper });

      const nameInput = screen.getByLabelText(/^key name$/i, {
        selector: "#ssh-key-name",
      });
      const keyInput = screen.getByLabelText(/^public key$/i);
      const addButton = screen.getByRole("button", { name: /add ssh key/i });

      expect(addButton).toBeDisabled();

      await user.type(nameInput, "Test Key");
      await user.type(keyInput, "ssh-ed25519 AAAAC3");

      await waitFor(() => {
        expect(addButton).toBeEnabled();
      });
    });

    it("does not enable button with only whitespace in SSH key input", async () => {
      const user = userEvent.setup({ delay: null });

      render(<SshApiKeyPanel />, { wrapper });

      const keyInput = screen.getByLabelText(/^public key$/i);
      const addButton = screen.getByRole("button", { name: /add ssh key/i });

      await user.type(keyInput, "   ");

      await waitFor(() => {
        expect(addButton).toBeDisabled();
      });
    });
  });

  describe("Pagination", () => {
    it("does not show pagination when there is only one page", () => {
      mockSshKeys.data = {
        keys: [{ id: "ssh-1", name: "Key 1" }],
        totalPage: 1,
      };
      mockApiKeys.data = {
        keys: [{ id: "api-1", name: "Key 1" }],
        totalPage: 1,
      };

      render(<SshApiKeyPanel />, { wrapper });

      const paginationButtons = screen.queryAllByRole("button", {
        name: /^[0-9]+$/,
      });
      expect(paginationButtons.length).toBe(0);
    });

    it("shows pagination for SSH keys when there are multiple pages", () => {
      mockSshKeys.data = {
        keys: Array.from({ length: 10 }, (_, i) => ({
          id: `ssh-${i}`,
          name: `SSH Key ${i}`,
        })),
        totalPage: 3,
      };

      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByRole("button", { name: "1" })).toBeInTheDocument();
    });

    it("shows pagination for API keys when there are multiple pages", () => {
      mockApiKeys.data = {
        keys: Array.from({ length: 10 }, (_, i) => ({
          id: `api-${i}`,
          name: `API Key ${i}`,
        })),
        totalPage: 3,
      };

      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByRole("button", { name: "1" })).toBeInTheDocument();
    });

    it("hides pagination when loading SSH keys", () => {
      mockSshKeys.isLoading = true;
      mockSshKeys.data = {
        keys: [],
        totalPage: 3,
      };

      render(<SshApiKeyPanel />, { wrapper });

      const paginationButtons = screen.queryAllByRole("button", {
        name: /^[0-9]+$/,
      });
      expect(paginationButtons.length).toBe(0);
    });

    it("hides pagination when loading API keys", () => {
      mockApiKeys.isLoading = true;
      mockApiKeys.data = {
        keys: [],
        totalPage: 3,
      };

      render(<SshApiKeyPanel />, { wrapper });

      const paginationButtons = screen.queryAllByRole("button", {
        name: /^[0-9]+$/,
      });
      expect(paginationButtons.length).toBe(0);
    });

    it("hides pagination when there are no SSH keys", () => {
      mockSshKeys.data = {
        keys: [],
        totalPage: 1,
      };

      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByText(/no ssh keys yet/i)).toBeInTheDocument();
      const paginationButtons = screen.queryAllByRole("button", {
        name: /^[0-9]+$/,
      });
      expect(paginationButtons.length).toBe(0);
    });

    it("hides pagination when there are no API keys", () => {
      mockApiKeys.data = {
        keys: [],
        totalPage: 1,
      };

      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByText(/no api keys yet/i)).toBeInTheDocument();
      const paginationButtons = screen.queryAllByRole("button", {
        name: /^[0-9]+$/,
      });
      expect(paginationButtons.length).toBe(0);
    });

    it("keeps pagination available when the current page returns no SSH keys", () => {
      mockSshKeys.data = {
        keys: [],
        totalPage: 3,
      };

      render(<SshApiKeyPanel />, { wrapper });

      expect(screen.getByRole("button", { name: "1" })).toBeInTheDocument();
    });
  });
});
