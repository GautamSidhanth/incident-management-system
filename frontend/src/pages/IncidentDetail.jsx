import { useState, useEffect } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import './IncidentDetail.css'

function IncidentDetail() {
  const { id } = useParams()
  const navigate = useNavigate()
  const [data, setData] = useState(null)
  const [loading, setLoading] = useState(true)
  const [rca, setRca] = useState({
    category: 'Code Bug',
    fix_applied: '',
    prevention_steps: '',
    incident_start: '',
    incident_end: ''
  })
  const [transitioning, setTransitioning] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    fetchData()
  }, [id])

  const fetchData = async () => {
    try {
      const response = await fetch(`/api/v1/incidents/${id}`)
      if (!response.ok) throw new Error('Failed to fetch')
      const result = await response.json()
      setData(result)
    } catch (err) {
      console.error(err)
      setError('Could not load incident details.')
    } finally {
      setLoading(false)
    }
  }

  const handleStateChange = async (newState) => {
    setTransitioning(true)
    setError('')
    
    // For closed state, RCA is mandatory
    let payload = { state: newState }
    if (newState === 'CLOSED') {
      if (!rca.incident_start || !rca.incident_end || !rca.fix_applied || !rca.prevention_steps) {
        setError('All RCA fields are mandatory to close an incident.')
        setTransitioning(false)
        return
      }
      payload.rca = {
        category: rca.category,
        fix_applied: rca.fix_applied,
        prevention_steps: rca.prevention_steps,
        incident_start: new Date(rca.incident_start).toISOString(),
        incident_end: new Date(rca.incident_end).toISOString()
      }
    }

    try {
      const res = await fetch(`/api/v1/incidents/${id}/transition`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
      })
      if (!res.ok) {
        const errText = await res.text()
        throw new Error(errText || 'State transition failed')
      }
      await fetchData() // Refresh data
    } catch (err) {
      setError(err.message)
    } finally {
      setTransitioning(false)
    }
  }

  if (loading) return <div className="loading">Loading details...</div>
  if (!data || !data.work_item) return <div className="error">Incident not found</div>

  const wi = data.work_item
  const signals = data.signals || []

  return (
    <div className="incident-detail">
      <header className="detail-header glass-panel">
        <div className="header-top">
          <button onClick={() => navigate('/')} className="btn-back">&larr; Back to Dashboard</button>
          <div className="badges">
            <span className={`severity-badge severity-${wi.severity}`}>{wi.severity}</span>
            <span className="state-badge">{wi.state}</span>
          </div>
        </div>
        <h1>{wi.component_id}</h1>
        <p className="timestamp">Created: {new Date(wi.created_at).toLocaleString()}</p>
        
        {error && <div className="error-banner">{error}</div>}

        {wi.state !== 'CLOSED' && (
          <div className="action-buttons">
            {wi.state === 'OPEN' && (
              <button className="btn btn-primary" onClick={() => handleStateChange('INVESTIGATING')} disabled={transitioning}>
                Begin Investigation
              </button>
            )}
            {wi.state === 'INVESTIGATING' && (
              <button className="btn btn-primary" onClick={() => handleStateChange('RESOLVED')} disabled={transitioning}>
                Mark as Resolved
              </button>
            )}
            {wi.state === 'RESOLVED' && (
              <button className="btn btn-primary" onClick={() => document.getElementById('rca-form').scrollIntoView()} disabled={transitioning}>
                Fill RCA & Close
              </button>
            )}
          </div>
        )}
      </header>

      <div className="detail-content">
        <div className="signals-section">
          <h2>Raw Signals (Data Lake)</h2>
          <div className="signals-list">
            {signals.map(sig => (
              <div key={sig.id} className="signal-item glass-panel">
                <div className="sig-time">{new Date(sig.timestamp).toLocaleString()}</div>
                <div className="sig-msg">{sig.message}</div>
              </div>
            ))}
            {signals.length === 0 && <p>No raw signals found.</p>}
          </div>
        </div>

        {wi.state === 'RESOLVED' && (
          <div id="rca-form" className="rca-section glass-panel">
            <h2>Root Cause Analysis (Required to Close)</h2>
            <div className="form-group">
              <label>Incident Start</label>
              <input type="datetime-local" className="input-field" 
                value={rca.incident_start} onChange={e => setRca({...rca, incident_start: e.target.value})} />
            </div>
            <div className="form-group">
              <label>Incident End</label>
              <input type="datetime-local" className="input-field" 
                value={rca.incident_end} onChange={e => setRca({...rca, incident_end: e.target.value})} />
            </div>
            <div className="form-group">
              <label>Category</label>
              <select className="input-field" value={rca.category} onChange={e => setRca({...rca, category: e.target.value})}>
                <option value="Code Bug">Code Bug</option>
                <option value="Infrastructure">Infrastructure</option>
                <option value="Third-party Outage">Third-party Outage</option>
                <option value="Human Error">Human Error</option>
              </select>
            </div>
            <div className="form-group">
              <label>Fix Applied</label>
              <textarea className="input-field" rows="3"
                value={rca.fix_applied} onChange={e => setRca({...rca, fix_applied: e.target.value})}></textarea>
            </div>
            <div className="form-group">
              <label>Prevention Steps</label>
              <textarea className="input-field" rows="3"
                value={rca.prevention_steps} onChange={e => setRca({...rca, prevention_steps: e.target.value})}></textarea>
            </div>
            <button className="btn btn-primary full-width" onClick={() => handleStateChange('CLOSED')} disabled={transitioning}>
              Submit RCA & Close Incident
            </button>
          </div>
        )}

        {wi.state === 'CLOSED' && wi.rca && (
           <div className="rca-section glass-panel">
             <h2>Root Cause Analysis</h2>
             <div className="rca-readonly">
                <p><strong>Category:</strong> {wi.rca.category}</p>
                <p><strong>Fix:</strong> {wi.rca.fix_applied}</p>
                <p><strong>Prevention:</strong> {wi.rca.prevention_steps}</p>
                <p><strong>MTTR:</strong> {wi.rca.mttr_minutes.toFixed(2)} minutes</p>
             </div>
           </div>
        )}
      </div>
    </div>
  )
}

export default IncidentDetail
