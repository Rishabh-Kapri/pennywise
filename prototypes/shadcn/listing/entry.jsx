import chat from "@/features/agent/components/AgentChat.module.css";
import { SparkleIcon } from "../../../react-frontend/node_modules/@phosphor-icons/react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";
import "@/styles/index.css";
import "@/styles/theme.css";
import { ThemeProvider } from "@/components/theme/ThemeProvider";
import { Navbar } from "@/components/layout/Navbar/Navbar";
import layout from "@/components/layout/Layout/Layout.module.css";
import { Transaction } from "@/features/transactions/components/Transaction/Transaction";
import { Sample } from "./listings";
createRoot(document.getElementById("root")).render(
  <ThemeProvider>
    <MemoryRouter initialEntries={["/transactions"]}>
      <Sample>
        <div
          className={layout.layout}
          onClickCapture={(e) => {
            if (e.target.closest("a")) e.preventDefault();
          }}
        >
          <Navbar />
          <div className={layout.mainWrapper}>
            <main className={layout.mainContent}>
              <Transaction />
            </main>
            <aside className={chat.agentPanel}>
              <button
                type="button"
                className={chat.launcher}
                aria-disabled="true"
              >
                <SparkleIcon size={18} />
                <span>Ask Penny</span>
              </button>
            </aside>
          </div>
        </div>
      </Sample>
    </MemoryRouter>
  </ThemeProvider>,
);
