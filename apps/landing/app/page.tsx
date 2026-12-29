import { WorkflowSection } from "@/components/workflow"
import { FeaturesSection } from "@/components/feature"
import { BottomCTA } from "@/components/bottom-cta"
import { HeroSection } from "@/components/hero"
import { Footer } from "@/components/footer"
import { Navbar } from "@/components/navbar"

export default function LandingPage() {
  return (
    <>
      <a className="skip" href="#main">
        Skip to content
      </a>
      <Navbar />
      <main id="main">
        <HeroSection />
        <WorkflowSection />
        <FeaturesSection />
        <BottomCTA />
      </main>
      <Footer />
    </>
  )
}
