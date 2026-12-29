import type { ComponentProps, ReactNode } from "react";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, fireEvent } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { Header } from "./header";

vi.mock("next/link", () => ({
  __esModule: true,
  default: ({
    children,
    ...props
  }: ComponentProps<"a"> & { children: ReactNode }) => (
    <a {...props}>{children}</a>
  ),
}));

vi.mock("next/image", () => ({
  __esModule: true,
  default: ({ src, alt, ...props }: ComponentProps<"img">) => (
    // eslint-disable-next-line @next/next/no-img-element
    <img src={src} alt={alt} {...props} />
  ),
}));


vi.mock("next/navigation", () => ({
  useRouter: () => ({
    push: vi.fn(),
    refresh: vi.fn(),
  }),
  usePathname: () => "/",
}));

function renderWithQueryClient(component: ReactNode) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
      },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>{component}</QueryClientProvider>
  );
}

describe("Header", () => {
  it("renders brand link with correct label and href", () => {
    renderWithQueryClient(<Header />);

    const brandLink = screen.getByRole("link", { name: /Hasir/ });

    expect(brandLink).toBeInTheDocument();
    expect(brandLink).toHaveAttribute("href", "/dashboard");
  });

  it("renders search input with shortcut hint", () => {
    renderWithQueryClient(<Header />);

    const searchInput = screen.getByRole("searchbox", { name: /search/i });
    const modifierKey = screen.getByText(/⌘|Ctrl/);
    const keyHint = screen.getByText("K");

    expect(searchInput).toBeInTheDocument();
    expect(modifierKey).toBeInTheDocument();
    expect(keyHint).toBeInTheDocument();
  });

  it("opens the create popover when the create button is clicked", async () => {
    const user = userEvent.setup();

    renderWithQueryClient(<Header />);

    const createButton = screen.getByRole("button", { name: /create/i });
    await user.click(createButton);

    expect(
      screen.getByRole("button", { name: /create organization/i })
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /create repository/i })
    ).toBeInTheDocument();
  });

  it("opens the create repository dialog with name and visibility fields", async () => {
    const user = userEvent.setup();

    renderWithQueryClient(<Header />);

    const createButton = screen.getByRole("button", { name: /create/i });
    await user.click(createButton);

    const createRepoItem = screen.getByRole("button", {
      name: /create repository/i,
    });
    await user.click(createRepoItem);

    expect(
      screen.getByRole("heading", { name: /create repository/i })
    ).toBeInTheDocument();

    expect(screen.getByRole("textbox", { name: /name/i })).toBeInTheDocument();

    expect(screen.getByRole("radio", { name: /public/i })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: /private/i })).toBeInTheDocument();
  });

  it("renders profile button with user menu", async () => {
    const user = userEvent.setup();
    renderWithQueryClient(<Header />);

    const avatarButton = screen.getByRole("button", {
      name: /open user menu/i,
    });
    expect(avatarButton).toBeInTheDocument();

    await user.click(avatarButton);

    expect(
      screen.getByRole("button", { name: /profile/i })
    ).toBeInTheDocument();
  });

  it("clears a search with Escape without leaving the input", async () => {
    const user = userEvent.setup();
    renderWithQueryClient(<Header />);

    const search = screen.getByRole("searchbox", { name: /search/i });
    await user.type(search, "proto");
    expect(search).toHaveValue("proto");
    await user.keyboard("{Escape}");

    expect(search).toHaveValue("");
    expect(search).toHaveFocus();
  });

  it("focuses the search input when ⌘K is pressed", () => {
    renderWithQueryClient(<Header />);

    const searchInput = screen.getByRole("searchbox", { name: /search/i });
    expect(searchInput).not.toHaveFocus();

    fireEvent.keyDown(window, { key: "k", metaKey: true });

    expect(searchInput).toHaveFocus();
  });

  it("focuses the search input when Ctrl+K is pressed", () => {
    renderWithQueryClient(<Header />);

    const searchInput = screen.getByRole("searchbox", { name: /search/i });
    expect(searchInput).not.toHaveFocus();

    fireEvent.keyDown(window, { key: "k", ctrlKey: true });

    expect(searchInput).toHaveFocus();
  });
});
